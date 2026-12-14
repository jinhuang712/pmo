package engine

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"

	pmo "github.com/jinhuang712/pmo"
	"github.com/jinhuang712/pmo/internal/skillsync"
)

// What `pmo skills` says, from internal/skillsync.
type (
	// SkillStatus is what one coding agent holds of the skills of pmo.
	SkillStatus = skillsync.Status
	// SkillOptions are what an install of the skills may be told.
	SkillOptions = skillsync.Options
	// SkillInstall is what an install of the skills did.
	SkillInstall = skillsync.Result
	// SkillWritten is a file that an install wrote, or would write.
	SkillWritten = skillsync.Written
	// SkillSkipped is what an install left alone, and why.
	SkillSkipped = skillsync.Skipped
)

// SkillStale is the state of an agent whose copy is older than the skills that this pmo carries, or differs from them.
const SkillStale = skillsync.StateStale

// skillsMachine is the machine that the skills are written to: the home folder of the person who runs pmo, as
// $HOME says it, and the programs on their PATH. A test points $HOME at a temp folder.
func skillsMachine(version string) (skillsync.Env, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return skillsync.Env{}, fmt.Errorf("cannot find the home folder: %w", err)
	}
	home = filepath.Clean(home)
	return skillsync.Env{Home: home, Version: version, Skills: pmo.Skills(), LookPath: exec.LookPath, Getenv: os.Getenv, Apps: macApps(home)}, nil
}

// macApps are the app folders of a Mac: ~/Applications, and /Applications for the person whose home folder it is, so
// that a test with $HOME in a temp folder does not find the apps of the machine it runs on. Other systems have none.
func macApps(home string) []string {
	if runtime.GOOS != "darwin" {
		return nil
	}
	apps := []string{filepath.Join(home, "Applications")}
	if u, err := user.Current(); err == nil && filepath.Clean(u.HomeDir) == home {
		apps = append(apps, "/Applications")
	}
	return apps
}

// SkillHome is the home folder that the skills are written below.
func SkillHome() (string, error) {
	e, err := skillsMachine("")
	return e.Home, err
}

// SkillReport says what each coding agent holds of the skills that this pmo, of the given version, carries.
func SkillReport(version string) ([]SkillStatus, error) {
	e, err := skillsMachine(version)
	if err != nil {
		return nil, err
	}
	return skillsync.Report(e)
}

// InstallSkills writes the skills for the named agents, or for each agent found when none is named. An unknown
// agent is a usage error.
func InstallSkills(version string, names []string, o SkillOptions) (SkillInstall, error) {
	e, err := skillsMachine(version)
	if err != nil {
		return SkillInstall{}, err
	}
	res, err := skillsync.Install(e, names, o)
	if ua, ok := errors.AsType[*skillsync.UnknownAgentError](err); ok {
		return res, &Error{Usage: true, Msg: "skills: " + ua.Error(), Cause: ua}
	}
	return res, err
}
