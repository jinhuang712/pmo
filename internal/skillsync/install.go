package skillsync

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Options are what an install may be told.
type Options struct {
	// DryRun makes every check and writes nothing.
	DryRun bool
	// Force replaces a skill that pmo did not write, such as a copy that was made by hand.
	Force bool
}

// Written is one file that an install wrote, or with DryRun would write.
type Written struct {
	Path   string `json:"path"`
	Skill  string `json:"skill"`
	Action string `json:"action"`
	// Agents are the agents that read the file. Codex and Gemini CLI share one.
	Agents []string `json:"agents"`
}

// Skipped is an agent, or a file, that an install left alone, and why.
type Skipped struct {
	Agents []string `json:"agents"`
	Path   string   `json:"path,omitempty"`
	Reason string   `json:"reason"`
}

// Result is what an install did.
type Result struct {
	Written []Written `json:"written"`
	Skipped []Skipped `json:"skipped"`
}

// target is a folder to write, and the agents that read it.
type target struct {
	dir    string
	agents []string
}

// Install writes the skills for the named agents, or for every agent found on the machine when none is named.
//
// An agent that its plugin serves is left alone unless it is named, and so is an agent that reads a folder that
// already holds the skills; none holds two copies by accident. An agent that is not found is skipped when no name
// asks for it. A skill that pmo did not write is never replaced without Force.
func Install(e Env, names []string, o Options) (Result, error) {
	chosen, err := choose(names)
	if err != nil {
		return Result{}, err
	}
	res := Result{Written: []Written{}, Skipped: []Skipped{}}
	targets, err := plan(e, chosen, len(names) > 0, &res)
	if err != nil {
		return res, err
	}
	for _, t := range targets {
		if err := writeTarget(e, t, o, &res); err != nil {
			return res, err
		}
	}
	return res, nil
}

// plan says which folders are written for which agents, and notes the agents that are left alone.
func plan(e Env, chosen []Agent, named bool, res *Result) ([]*target, error) {
	var targets []*target
	planned := map[string]bool{}
	for _, a := range chosen {
		s, err := status(e, a, planned)
		if err != nil {
			return nil, err
		}
		if write, say := decide(s, named); !write {
			if say {
				res.Skipped = append(res.Skipped, Skipped{Agents: []string{a.Name}, Reason: s.Text()})
			}
			continue
		}
		targets = addTarget(targets, planned, s.Dir, a.Name)
	}
	return targets, nil
}

// UnknownAgentError is a name that is the name of no agent.
type UnknownAgentError struct{ Name string }

func (e *UnknownAgentError) Error() string {
	known := make([]string, len(Agents))
	for i, a := range Agents {
		known[i] = a.Name
	}
	return fmt.Sprintf("unknown agent %q; the agents are %s", e.Name, strings.Join(known, ", "))
}

// choose is the agents that the names say, in the order of Agents; all of them when no name is given.
func choose(names []string) ([]Agent, error) {
	if len(names) == 0 {
		return Agents, nil
	}
	want := map[string]bool{}
	for _, n := range names {
		if _, ok := Lookup(n); !ok {
			return nil, &UnknownAgentError{Name: n}
		}
		want[n] = true
	}
	var out []Agent
	for _, a := range Agents {
		if want[a.Name] {
			out = append(out, a)
		}
	}
	return out, nil
}

// decide says whether an agent is written to, and whether a skip is worth a line. A named agent is written even when
// it is not found or its plugin serves it, since the person asked. An agent that another folder serves is never
// written, since a second copy would show twice. An agent that is not found and not named is left out quietly.
func decide(s Status, named bool) (write, say bool) {
	switch {
	case s.State == StateShared:
		return false, true
	case named:
		return true, false
	case s.State == StatePlugin:
		return false, true
	case !s.Found:
		return false, false
	}
	return true, false
}

// addTarget puts an agent on the folder that it is written to, once for each folder.
func addTarget(targets []*target, planned map[string]bool, dir, agent string) []*target {
	if planned[dir] {
		for _, t := range targets {
			if t.dir == dir {
				t.agents = append(t.agents, agent)
			}
		}
		return targets
	}
	planned[dir] = true
	return append(targets, &target{dir: dir, agents: []string{agent}})
}

// writeTarget brings every skill of a folder up to date.
func writeTarget(e Env, t *target, o Options, res *Result) error {
	files, err := e.files(t.dir)
	if err != nil {
		return err
	}
	for _, f := range files {
		switch {
		case f.state == StateCurrent:
			continue
		case f.state == "foreign" && !o.Force:
			res.Skipped = append(res.Skipped, Skipped{
				Agents: t.agents, Path: f.path, Reason: "not written by pmo; --force replaces it",
			})
			continue
		}
		action := "would write"
		if !o.DryRun {
			if err := writeFile(f.path, f.want); err != nil {
				return err
			}
			action = "wrote"
		}
		res.Written = append(res.Written, Written{Path: f.path, Skill: f.skill, Action: action, Agents: t.agents})
	}
	return nil
}

// folderMode is the permission of a folder that is made for skills: the person who runs pmo reads and writes it.
const folderMode = 0o750

// writeFile puts the file in place whole or not at all, so that an agent never reads half a skill.
func writeFile(path string, content []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, folderMode); err != nil {
		return fmt.Errorf("skills: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".SKILL.md-*")
	if err != nil {
		return fmt.Errorf("skills: %w", err)
	}
	_, err = tmp.Write(content)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("skills: %w", err)
	}
	return nil
}
