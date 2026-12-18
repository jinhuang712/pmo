package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// commitAt commits everything with a moment as its author date, in seconds.
func (p *project) commitAt(at int, more ...string) {
	p.t.Helper()
	p.git("add", "-A")
	p.git(append([]string{"commit", "-q", "--allow-empty", "-m", "x", fmt.Sprintf("--date=@%d +0000", at)}, more...)...)
}

// deleteCommitted commits a file and then deletes it, as evidence that a proof names and that later went missing: a
// path the history never held is an input of the proof and not evidence.
func (p *project) deleteCommitted(name string) {
	p.t.Helper()
	p.writeEvidence(name)
	p.git("add", "--", name)
	p.git("commit", "-q", "-m", "add "+name)
	if err := os.Remove(filepath.Join(p.dir, name)); err != nil {
		p.t.Fatal(err)
	}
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
	t.Parallel()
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
	t.Parallel()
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

// wantSameTimes compares the times that go on from the kept past with those of a full read.
func (p *project) wantSameTimes(step, id string) {
	p.t.Helper()
	kept := p.times(id)
	if err := os.Remove(filepath.Join(p.dir, ".git", "pmo-times.json")); err != nil {
		p.t.Fatalf("%s: the past was not kept: %v", step, err)
	}
	if whole := p.times(id); kept != whole {
		p.t.Errorf("%s: %s: %s from the kept past; want %s", step, id, kept, whole)
	}
}

func TestTheKeptPastGivesTheTimesOfAFullRead(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "One")
	p.commitAt(100)
	p.wantSameTimes("the first commit", "one")
	p.pmoOK("rename", "one", "uno")
	p.pmoOK("set", "uno", "status=building")
	p.commitAt(200)
	p.wantSameTimes("a commit more", "uno")
	p.write("other.txt", "x")
	p.commitAt(210)
	p.wantSameTimes("a commit without the store", "uno")
	good := p.read("project.pmo")
	p.write("project.pmo", "<<<<<<< ours\n"+good)
	p.commitAt(220, "--no-verify")
	p.write("project.pmo", good)
	p.pmoOK("set", "uno", "status=claimed")
	p.commitAt(230)
	p.wantSameTimes("a version that does not parse", "uno")
	main := strings.TrimSpace(p.git("branch", "--show-current"))
	p.git("checkout", "-q", "-b", "side")
	p.pmoOK("set", "uno", "status=verified")
	p.commitAt(300)
	p.wantSameTimes("another branch", "uno")
	p.git("checkout", "-q", main)
	p.wantSameTimes("back on the first branch", "uno")
	p.git("checkout", "-q", "side")
	p.times("uno") // the past is kept at a commit that the merge brings in from the side
	p.git("checkout", "-q", main)
	p.git("merge", "-q", "--no-ff", "-m", "merge", "side")
	p.commitAt(400, "--amend")
	p.wantSameTimes("a merge", "uno")
	p.pmoOK("set", "uno", "summary=new words")
	p.commitAt(500, "--amend")
	p.wantSameTimes("a commit made again", "uno")
}

func TestNoTimesOutsideGit(t *testing.T) {
	skipIfPacked(t, "init creates its own project with the default format")
	t.Parallel()
	p := &project{t: t, dir: t.TempDir()}
	p.pmoOK("init")
	p.add("feature", "One")
	p.wantTimes("one", "none")
}

// The upgrade moves every place in the work of a checkpoint from the items to the links, and changes no item for
// the past; nor does a new place in version 2.
func TestAHistoryAcrossTheUpgradeSeesNoChangeAtTheUpgrade(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "Near" --id near
add feature "Ant" --id ant
add feature "Bee" --id bee
plan ant bee --in near --first
`, "batch")
	p.commitAt(100)
	p.pmoOK("upgrade")
	p.commitAt(200)
	p.pmoOK("plan", "bee", "--first")
	p.commitAt(300)
	p.pmoOK("set", "bee", "title=Bee two")
	p.commitAt(400)
	p.wantTimes("near", "added 100, changed 100, idea 100")
	p.wantTimes("ant", "added 100, changed 100, idea 100")
	p.wantTimes("bee", "added 100, changed 400, idea 100")
}

// A history of packed versions, read by fingerprints, gives the same times as the same history in text form.
func TestAPackedHistoryGivesTheTimesOfTheText(t *testing.T) {
	t.Parallel()
	steps := []string{
		"add feature Ant --id ant\nadd feature Bee --id bee\nadd checkpoint Near --id near",
		"set ant status=building\nadd feature Cat --id cat",
		"set bee title=Bee-two\nrm cat",
		"set ant status=verified proof=a-test",
		"add feature Dog --id dog",
	}
	ids := []string{"ant", "bee", "near", "dog"}
	text, packed := newProject(t), newProject(t)
	text.textOnly("it compares a store in text form with a packed one")
	packed.pmoOK("upgrade")
	for k, s := range steps {
		for _, p := range []*project{text, packed} {
			p.pmoInOK(s+"\n", "batch")
			p.commitAt(100 * (k + 1))
		}
	}
	if !packed.isPacked() || text.isPacked() {
		t.Fatal("the stores do not have the forms the test needs")
	}
	for _, id := range ids {
		if got, want := packed.times(id), text.times(id); got != want {
			t.Errorf("%s: packed %s, text %s", id, got, want)
		}
	}
	packed.wantTimes("ant", "added 100, changed 400, idea 100, building 200, verified 400")
	packed.wantTimes("bee", "added 100, changed 300, idea 100")
}
