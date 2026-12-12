package skillsync

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The states of an agent, as `pmo skills --json` says them.
const (
	StateCurrent    = "current"
	StateStale      = "stale"
	StateMissing    = "missing"
	StateIncomplete = "incomplete"
	StateBlocked    = "blocked"
	StateNotFound   = "not-found"
	StatePlugin     = "plugin"
	StateShared     = "shared"
)

// The version of pmo stands in the last line of every file that pmo writes, as an HTML comment. A comment after the
// frontmatter is ignored by every agent that reads the file, and it needs no new frontmatter key, which a parser
// that checks keys (the portable skill format of Claude does) would refuse.
const (
	markerOpen  = "<!-- pmo-skill: "
	markerClose = " -->"
)

// installedName is the name that a skill has where it is installed, which is also its folder. The folders of several
// agents are shared with the skills of other people, and a bare `dashboard` or `uiux` would clash with one of them, so
// every skill but `pmo` takes the prefix `pmo-`. The plugins keep the bare names, since they name them `pmo:<skill>`.
func installedName(name string) string {
	if name == "pmo" || strings.HasPrefix(name, "pmo-") {
		return name
	}
	return "pmo-" + name
}

// render is the file that pmo writes for a skill: the embedded text with the installed name in its frontmatter, since
// the Agent Skills format wants `name` to equal the name of the folder (https://agentskills.io/specification), and the
// version that wrote it.
func render(src []byte, name, version string) []byte {
	lines := strings.Split(strings.TrimRight(string(src), "\n"), "\n")
	if len(lines) > 0 && lines[0] == "---" {
		for i := 1; i < len(lines) && lines[i] != "---"; i++ {
			if strings.HasPrefix(lines[i], "name:") {
				lines[i] = "name: " + name
				break
			}
		}
	}
	return []byte(strings.Join(lines, "\n") + "\n\n" + markerOpen + version + markerClose + "\n")
}

// writtenBy is the version of pmo that a file says wrote it. Without the comment pmo did not write the file.
func writtenBy(content []byte) (string, bool) {
	lines := strings.Split(strings.TrimRight(string(content), "\n"), "\n")
	last := lines[len(lines)-1]
	if v, ok := strings.CutPrefix(last, markerOpen); ok {
		return strings.CutSuffix(v, markerClose)
	}
	return "", false
}

// Status is what one agent holds of the skills.
type Status struct {
	Agent string `json:"agent"`
	// Dir is the folder that the skills are written to.
	Dir string `json:"dir"`
	// Found says whether the agent is on the machine, whatever the folder holds: a folder is shared.
	Found bool   `json:"found"`
	State string `json:"state"`
	// Version is the version that wrote the oldest file found, when the state is stale.
	Version string `json:"version,omitempty"`
	// By is the folder whose copy serves the agent, when the state is shared.
	By string `json:"by,omitempty"`
	// Skills names the skills that make the state incomplete or blocked.
	Skills []string `json:"skills,omitempty"`
}

// Text is the state in words, as `pmo skills` prints it.
func (s Status) Text() string {
	switch s.State {
	case StateStale:
		return "stale (" + s.Version + ")"
	case StateIncomplete:
		return "incomplete (missing " + strings.Join(s.Skills, ", ") + ")"
	case StateBlocked:
		return "blocked (" + strings.Join(s.Skills, ", ") + " not written by pmo)"
	case StateNotFound:
		return "agent not found"
	case StatePlugin:
		return "served by plugin"
	case StateShared:
		return "served by " + s.By
	}
	return s.State
}

// skillFile is the file of one skill in one folder, and how it stands against the embedded one.
type skillFile struct {
	skill, path, state, version string
	want                        []byte
}

// names lists the skills that the binary carries.
func (e Env) names() ([]string, error) {
	entries, err := fs.ReadDir(e.Skills, ".")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, ent := range entries {
		if ent.IsDir() {
			out = append(out, ent.Name())
		}
	}
	return out, nil
}

// files reads how every skill stands in a folder.
func (e Env) files(dir string) ([]skillFile, error) {
	names, err := e.names()
	if err != nil {
		return nil, err
	}
	out := make([]skillFile, 0, len(names))
	for _, n := range names {
		src, err := fs.ReadFile(e.Skills, n+"/SKILL.md")
		if err != nil {
			return nil, err
		}
		inst := installedName(n)
		f := skillFile{skill: inst, path: filepath.Join(dir, inst, "SKILL.md"), want: render(src, inst, e.Version)}
		if err := f.read(); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

// read finds the state of the file: missing, current, stale with the version that wrote it, or foreign.
func (f *skillFile) read() error {
	got, err := os.ReadFile(f.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		f.state = StateMissing
		return nil
	case err != nil:
		return fmt.Errorf("skills: %w", err)
	}
	v, ours := writtenBy(got)
	switch {
	case !ours:
		f.state = "foreign"
	case bytes.Equal(got, f.want):
		f.state = StateCurrent
	default:
		f.state, f.version = StateStale, v
	}
	return nil
}

// fold is the state of a folder from the state of its files: the worst of them.
func fold(files []skillFile) (state, version string, skills []string) {
	pick := func(s string) []string {
		var out []string
		for _, f := range files {
			if f.state == s {
				out = append(out, f.skill)
			}
		}
		return out
	}
	switch missing, foreign := pick(StateMissing), pick("foreign"); {
	case len(foreign) > 0:
		return StateBlocked, "", foreign
	case len(missing) == len(files):
		return StateMissing, "", nil
	case len(pick(StateStale)) > 0:
		for _, f := range files {
			if f.state == StateStale {
				return StateStale, f.version, nil
			}
		}
	case len(missing) > 0:
		return StateIncomplete, "", missing
	}
	return StateCurrent, "", nil
}

// holdsPmo says whether a folder holds a skill that pmo wrote.
func holdsPmo(files []skillFile) bool {
	return slices.ContainsFunc(files, func(f skillFile) bool { return f.state == StateCurrent || f.state == StateStale })
}

// Report says what each agent holds, in the order of Agents.
func Report(e Env) ([]Status, error) {
	out := make([]Status, 0, len(Agents))
	for _, a := range Agents {
		s, err := status(e, a, nil)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// status is what the agent holds. planned holds the folders that an install in progress is about to fill, which
// serve an agent that reads them as much as a folder that is filled.
func status(e Env, a Agent, planned map[string]bool) (Status, error) {
	s := Status{Agent: a.Name, Dir: a.Dir(e), Found: a.Found(e)}
	if a.Plugin != nil && a.Plugin(e) {
		s.State = StatePlugin
		return s, nil
	}
	own, err := e.files(s.Dir)
	if err != nil {
		return s, err
	}
	if s.State, s.Version, s.Skills = fold(own); s.State != StateMissing {
		return s, nil
	}
	by, err := servedBy(e, a, planned)
	if err != nil {
		return s, err
	}
	switch {
	case !s.Found:
		s.State = StateNotFound
	case by != "":
		s.State, s.By = StateShared, by
	}
	return s, nil
}

// servedBy is the other folder that the agent reads and that holds the skills, or "".
func servedBy(e Env, a Agent, planned map[string]bool) (string, error) {
	for _, r := range a.Reads {
		dir := r(e)
		if planned[dir] {
			return dir, nil
		}
		files, err := e.files(dir)
		if err != nil {
			return "", err
		}
		if holdsPmo(files) {
			return dir, nil
		}
	}
	return "", nil
}
