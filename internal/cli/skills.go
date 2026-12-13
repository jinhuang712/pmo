package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// skills answers `pmo skills [install [<agent>...]]`. It needs no store.
func (c *call) skills() error {
	var force bool
	c.flags()
	c.fs.BoolVar(&force, "force", false, "with install, replace a skill that pmo did not write")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	home, err := engine.SkillHome()
	if err != nil {
		return fail("skills: %v", err)
	}
	if len(pos) == 0 {
		if c.dry || force {
			return usageErr("skills: --dry-run and --force belong to `pmo skills install`")
		}
		return c.listSkills(home)
	}
	if pos[0] != "install" {
		return usageErr("skills: expected nothing or install [<agent>...]")
	}
	return c.installSkills(home, pos[1:], engine.SkillOptions{DryRun: c.dry, Force: force})
}

// listSkills prints a line for each agent: its name, the folder its skills go to and what it holds.
func (c *call) listSkills(home string) error {
	rep, err := engine.SkillReport(Version)
	if err != nil {
		return fail("%v", err)
	}
	if c.json {
		return c.printJSON(map[string]any{"pmo": Version, "agents": rep})
	}
	for _, s := range rep {
		c.printf("%-12s %s  %s\n", s.Agent, tilde(home, s.Dir), replaceHome(home, s.Text()))
	}
	if slicesHas(rep, engine.SkillStale) {
		fmt.Fprintln(c.env.Stderr, "pmo: reminder: a stale copy is older than this pmo; `pmo skills install` writes the current one")
	}
	return nil
}

// tilde writes the home folder of a path as ~, since a line of output is read by a person.
func tilde(home, path string) string {
	home = filepath.Clean(home)
	path = filepath.Clean(path)
	if rest, ok := strings.CutPrefix(path, home+string(os.PathSeparator)); ok {
		return "~" + string(os.PathSeparator) + rest
	}
	return path
}

func replaceHome(home, s string) string {
	return strings.ReplaceAll(s, filepath.Clean(home), "~")
}

func slicesHas(rep []engine.SkillStatus, state string) bool {
	for _, s := range rep {
		if s.State == state {
			return true
		}
	}
	return false
}

// installSkills writes the skills for the named agents, and prints a line for each file written or left alone.
func (c *call) installSkills(home string, names []string, o engine.SkillOptions) error {
	res, err := engine.InstallSkills(Version, names, o)
	if err != nil {
		if len(res.Written) > 0 {
			return fail("%v (after writing %s)", err, count(len(res.Written), "file"))
		}
		return err
	}
	if c.json {
		if err := c.printJSON(map[string]any{
			"pmo": Version, "dry_run": o.DryRun, "written": res.Written, "skipped": res.Skipped,
		}); err != nil {
			return err
		}
	} else {
		c.printInstall(home, res)
	}
	if o.DryRun {
		fmt.Fprintf(c.env.Stderr, "pmo: dry run: nothing written; would write %s\n", count(len(res.Written), "file"))
	}
	return nil
}

func (c *call) printInstall(home string, res engine.SkillInstall) {
	for _, w := range res.Written {
		c.printf("%s %s  (%s)\n", w.Action, tilde(home, w.Path), strings.Join(w.Agents, ", "))
	}
	for _, s := range res.Skipped {
		where := strings.Join(s.Agents, ", ")
		if s.Path != "" {
			where = tilde(home, s.Path) + " (" + where + ")"
		}
		c.printf("skipped %s: %s\n", where, replaceHome(home, s.Reason))
	}
	if len(res.Written)+len(res.Skipped) == 0 {
		c.printf("nothing to write: every agent found holds the current skills, or none is found; name one with `pmo skills install <agent>`\n")
	}
}
