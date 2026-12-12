package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFilesHangOnAnItem(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("screen", "The roadmap")
	if err := os.Mkdir(filepath.Join(p.dir, "shots"), 0o750); err != nil {
		t.Fatal(err)
	}
	p.write("shots/a b.png", "x")
	p.write("notes.pdf", "x")
	if out := p.pmoOK("attach", "the-roadmap", "shots/a b.png", "notes.pdf"); out != "the-roadmap  notes.pdf, shots/a b.png\n" {
		t.Errorf("attach: %q", out)
	}
	stored := p.storeText()
	p.pmoOK("attach", "the-roadmap", "notes.pdf")
	if p.storeText() != stored {
		t.Error("a file that is there already changes nothing")
	}
	wantLines(t, p.read("UIUX.md"), "**Files** (2):", "- [notes.pdf](<notes.pdf>)", "- ![a b.png](<shots/a b.png>)")
	wantLines(t, p.pmoOK("show", "the-roadmap"), "files:    notes.pdf, shots/a b.png")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"attach", "the-roadmap", "gone.png"}, "gone.png is not a file"},
		{[]string{"attach", "the-roadmap", "shots"}, "shots is not a file"},
		{[]string{"attach", "the-roadmap", "../out.png"}, "not a file under the folder of the store"},
		{[]string{"detach", "the-roadmap", "gone.png"}, "gone.png does not hang on the-roadmap"},
	} {
		if r := p.pmo(c.args...); r.code != 1 || !strings.Contains(r.err, c.want) {
			t.Errorf("%v: exit %d %q, want a failure mentioning %q", c.args, r.code, r.err, c.want)
		}
	}
	// a file that is gone can still be taken off, also in a batch
	if err := os.Remove(filepath.Join(p.dir, "notes.pdf")); err != nil {
		t.Fatal(err)
	}
	p.pmoInOK("detach the-roadmap notes.pdf\n", "batch")
	wantLines(t, p.pmoOK("show", "the-roadmap"), "files:    shots/a b.png")
}

func TestCheckRemindsAndDoesNotFail(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "Alone", "--status", "agreed")
	if r := p.pmo("check"); r.code != 0 || r.err != "" || r.out != "" {
		t.Errorf("with no checkpoint there is no road to be off: exit %d %q %q", r.code, r.out, r.err)
	}
	p.write("look.png", "x")
	p.pmoInOK(`
add checkpoint "First" --status verified
add feature "Big" --status building
add feature "Part" --in big --status building
add feature "Group" --status agreed
add feature "Raised" --in group
add feature "Waiting" --status on-hold
add feature "Proven" --status verified
add screen "Look"
link first delivers big
link look draws big
attach look look.png
`, "batch")
	if err := os.Remove(filepath.Join(p.dir, "look.png")); err != nil {
		t.Fatal(err)
	}
	r := p.pmo("check")
	want := "pmo: reminder: verified with no proof (1): proven\n" +
		"pmo: reminder: a checkpoint is verified and something it delivers is not (1): first\n" +
		"pmo: reminder: a feature is agreed and no checkpoint delivers it (1): alone\n" +
		"pmo: reminder: a feature is being built and its screen has no picked option (1): big\n" +
		"pmo: reminder: a file that hangs on the item is missing (1): look\n"
	if r.code != 0 || r.out != "" || r.err != want+voiceHint+"\n" {
		t.Errorf("check: exit %d %q\n%s\nwant:\n%s", r.code, r.out, r.err, want)
	}
}
