package e2e

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// commitAt commits everything with a moment as its author date, in seconds.
func (p *project) commitAt(at int, more ...string) {
	p.t.Helper()
	p.git("add", "-A")
	p.git(append([]string{"commit", "-q", "--allow-empty", "-m", "x", fmt.Sprintf("--date=@%d +0000", at)}, more...)...)
}

// times reads from the dashboard when an item was added, changed and moved. A time of today is written as "now".
func (p *project) times(id string) string {
	p.t.Helper()
	p.pmoOK("dashboard")
	data, _ := splitPage(p.t, p.read("pmo.html"))
	var d struct {
		Items []struct {
			ID   string
			Time *struct {
				Added, Changed int
				Moves          [][2]any
			}
		}
	}
	if err := json.Unmarshal([]byte(data), &d); err != nil {
		p.t.Fatal(err)
	}
	name := func(at int) string {
		const longAgo = 1000
		if at > longAgo {
			return "now"
		}
		return fmt.Sprint(at)
	}
	for _, it := range d.Items {
		if it.ID == id && it.Time != nil {
			out := "added " + name(it.Time.Added) + ", changed " + name(it.Time.Changed)
			for _, m := range it.Time.Moves {
				at, _ := m[1].(float64)
				out += fmt.Sprintf(", %v %s", m[0], name(int(at)))
			}
			return out
		}
	}
	return "none"
}

func (p *project) wantTimes(id, want string) {
	p.t.Helper()
	if got := p.times(id); got != want {
		p.t.Errorf("%s: %s; want %s", id, got, want)
	}
}

func TestTimesComeFromGit(t *testing.T) {
	p := newProject(t)
	p.add("feature", "One")
	p.commitAt(100)
	p.pmoOK("set", "one", "status=building")
	p.add("feature", "Two")
	p.commitAt(200)
	// a new place is no change of the item, and a new ID is the same item
	p.pmoOK("move", "two", "--before", "one")
	p.pmoOK("rename", "one", "uno")
	p.commitAt(300)
	// a version that does not parse is passed over
	good := p.read("project.pmo")
	p.write("project.pmo", "<<<<<<< ours\n"+good)
	p.commitAt(350, "--no-verify")
	p.write("project.pmo", good)
	p.commitAt(360)
	p.wantTimes("two", "added 200, changed 200, idea 200")
	p.wantTimes("uno", "added 100, changed 300, idea 100, building 200")
	// what is not committed counts as made now
	p.pmoOK("set", "uno", "status=verified")
	p.add("feature", "New")
	p.wantTimes("uno", "added 100, changed now, idea 100, building 200, verified now")
	p.wantTimes("new", "added now, changed now, idea now")
}

func TestAMergeIsOneStepInTheHistory(t *testing.T) {
	p := newProject(t)
	p.add("feature", "One")
	p.commitAt(100)
	main := strings.TrimSpace(p.git("branch", "--show-current"))
	p.git("checkout", "-q", "-b", "side")
	for at, status := range map[int]string{200: "building", 250: "claimed"} {
		p.pmoOK("set", "one", "status="+status)
		p.commitAt(at)
	}
	p.pmoOK("set", "one", "status=claimed")
	p.commitAt(260)
	p.git("checkout", "-q", main)
	p.git("merge", "-q", "--no-ff", "-m", "merge", "side")
	p.commitAt(300, "--amend")
	p.wantTimes("one", "added 100, changed 300, idea 100, claimed 300")
}

func TestNoTimesOutsideGit(t *testing.T) {
	p := &project{t: t, dir: t.TempDir()}
	p.pmoOK("init")
	p.add("feature", "One")
	p.wantTimes("one", "none")
}
