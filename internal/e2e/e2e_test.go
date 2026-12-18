package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

// devVersion is what `pmo version` prints in a program built from a checkout and not by the release script.
var devVersion = regexp.MustCompile(`^pmo [0-9]+\.[0-9]+\.[0-9]+\+[0-9a-f]{12}(\.modified)?  formats 1 2  packed 1\n$`)

// fixture is a small project: a feature tree and two checkpoints.
type fixture struct {
	*project
	f1, f11, f2, c1, c2 string
}

var featureSeed = seededProject(func(p *project) fixture {
	var fx fixture
	fx.f1 = p.add("feature", "Writing the docs", "--summary", "the first thing", "--priority", "P1")
	fx.f11 = p.add("feature", "Push back", "--in", fx.f1, "--status", "verified")
	fx.f2 = p.add("feature", "Keeping the context")
	fx.c1 = p.add("checkpoint", "Alpha")
	fx.c2 = p.add("checkpoint", "Beta")
	return fx
})

func newFixture(t *testing.T) *fixture {
	t.Helper()
	p, fx := featureSeed(t)
	fx.project = p
	return &fx
}

// writtenDocs adds two docs that pmo writes, since the docs of the plan are not written: NOTES.md refers to features
// of the fixture, so it follows their titles, and PLAIN.md refers to nothing, so no write to the plan changes it.
func (fx *fixture) writtenDocs() {
	fx.t.Helper()
	fx.pmoInOK("Read [["+fx.f11+"]] and [["+fx.f2+"]].", "add", "doc", "Notes", "--id", "notes", "--path", "NOTES.md", "--body", "-")
	fx.pmoInOK("Nothing in here refers to the plan.", "add", "doc", "Plain", "--id", "plain", "--path", "PLAIN.md", "--body", "-")
}

// The lines of .gitattributes for the store: textAttr for a store in text form, and packedAttr for a packed one.
const (
	textAttr   = "*.pmo merge=pmo"
	packedAttr = "*.pmo binary merge=pmo diff=pmo"
)

// A new store is of the newest format, packed, and git takes it as binary, merges it with pmo and shows its diff as
// text from the start.
func TestInitInGitRepo(t *testing.T) {
	skipIfPacked(t, "init creates its own project with the default format")
	t.Parallel()
	dir := t.TempDir()
	p := &project{t: t, dir: dir}
	p.git("init", "-q")
	out := p.pmoOK("init")
	for _, want := range []string{
		"created project.pmo", "added `" + packedAttr + "` to .gitattributes", ".gitattributes merge=pmo-attrs",
		"project.pmo.lock", "set diff.pmo.textconv", "set merge.pmo.driver", "set merge.pmo-doc.driver", "set merge.pmo-attrs.driver",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("init output lacks %q:\n%s", want, out)
		}
	}
	if !p.isPacked() {
		t.Error("the new store is not packed")
	}
	if got := p.storeText(); got != "pmo 2\n" {
		t.Errorf("project.pmo = %q", got)
	}
	if got := p.read(".gitattributes"); got != packedAttr+"\n.gitattributes merge=pmo-attrs\n" {
		t.Errorf(".gitattributes = %q", got)
	}
	wantGitTakes(t, p, packedAttr)
	if !strings.Contains(p.read(".gitignore"), "project.pmo.lock\n") {
		t.Error(".gitignore lacks the lock file")
	}
	if drv := p.git("config", "--get", "merge.pmo.driver"); !strings.Contains(drv, "merge-file %O %A %B") {
		t.Errorf("driver = %q", drv)
	}
	made := p.read("project.pmo")
	if again := p.pmoOK("init"); again != "" {
		t.Errorf("a second init must print nothing, got %q", again)
	}
	if p.read("project.pmo") != made {
		t.Error("a second init changed the store")
	}
	p.commitAt(day(1))
	p.add("feature", "First", "--id", "first")
	diff := p.git("diff", "--", "project.pmo")
	wantAll(t, diff, "+== first", "+title: First")
	if strings.Contains(diff, "Binary files") {
		t.Errorf("git diff says binary:\n%s", diff)
	}
}

// wantGitTakes checks what git makes of the store: a packed one is binary, is merged with pmo and has its diff shown
// as text by pmo; one in text form is merged with pmo and is text to git.
func wantGitTakes(t *testing.T, p *project, rule string) {
	t.Helper()
	got := p.git("check-attr", "binary", "merge", "diff", "--", "project.pmo")
	if rule == packedAttr {
		wantAll(t, got, "binary: set", "merge: pmo", "diff: pmo")
	} else {
		wantAll(t, got, "binary: unspecified", "merge: pmo", "diff: unspecified")
	}
	if drv := p.git("config", "--get", "diff.pmo.textconv"); !strings.HasSuffix(strings.TrimSpace(drv), " text") {
		t.Errorf("diff.pmo.textconv = %q", drv)
	}
}

// A store that is there, of format 1, of format 2 in text form or packed, stays as it is, byte for byte, through init
// and a second init, which sets git up for the form the store has and upgrades nothing.
func TestInitKeepsAStoreThatIsThere(t *testing.T) {
	t.Parallel()
	m, err := store.Parse([]byte(upgradeAfter))
	if err != nil {
		t.Fatal(err)
	}
	m.Pack()
	packed, err := m.File()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		rule string
		data string
	}{
		{"format 1", textAttr, upgradeBefore},
		{"format 2 text", textAttr, upgradeAfter},
		{"packed", packedAttr, string(packed)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := &project{t: t, dir: t.TempDir()}
			p.git("init", "-q")
			p.write("project.pmo", tc.data)
			out := p.pmoOK("init")
			if strings.Contains(out, "created") {
				t.Errorf("init made a store:\n%s", out)
			}
			wantAll(t, out, "added `"+tc.rule+"` to .gitattributes", "set diff.pmo.textconv")
			wantGitTakes(t, p, tc.rule)
			if again := p.pmoOK("init"); again != "" {
				t.Errorf("a second init printed %q", again)
			}
			if p.read("project.pmo") != tc.data {
				t.Error("init changed the store")
			}
		})
	}
}

func TestInitOutsideGit(t *testing.T) {
	skipIfPacked(t, "init creates its own project with the default format")
	t.Parallel()
	p := &project{t: t, dir: t.TempDir()}
	out := p.pmoOK("init")
	if out != "created project.pmo\n" {
		t.Fatalf("%q", out)
	}
	if _, err := os.Stat(filepath.Join(p.dir, ".gitattributes")); err == nil {
		t.Error("no .gitattributes outside git")
	}
}

func TestAddSetMoveLinkAndReads(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	fx.pmoOK("link", fx.c1, "delivers", fx.f11)
	fx.pmoOK("link", fx.f11, "blocks", fx.f2)
	fx.pmoOK("set", fx.f11, "--body", "-")
	if r := fx.pmoIn("Waits for [["+fx.f2[:3]+"]] and\n== not an item\n", "set", fx.f11, "--body", "-"); r.code != 0 {
		t.Fatalf("set body: %s", r.err)
	}
	if got := fx.pmoOK("set", fx.f2, "status=agreed", "priority=P2", "summary=carry context"); got != fx.f2+"  agreed  Keeping the context\n" {
		t.Fatalf("set printed %q", got)
	}

	want := strings.Join([]string{
		fx.f1 + "  1  idea  P1  feature  Writing the docs",
		fx.f11 + "  1.1  verified  -  feature  Push back",
		fx.f2 + "  2  agreed  P2  feature  Keeping the context",
		fx.c1 + "  1  idea  -  checkpoint  Alpha",
		fx.c2 + "  2  idea  -  checkpoint  Beta",
	}, "\n") + "\n"
	if got := fx.pmoOK("list"); got != want {
		t.Fatalf("list:\n%s\nwant:\n%s", got, want)
	}
	wantTree := strings.Join([]string{
		"💭 1 Writing the docs — the first thing  [" + fx.f1 + "]",
		"  ✅ 1.1 Push back  [" + fx.f11 + "]",
		"⬜ 2 Keeping the context — carry context  [" + fx.f2 + "]",
		"💭 1 Alpha  1 of 1 verified  [" + fx.c1 + "]",
		"💭 2 Beta  [" + fx.c2 + "]",
	}, "\n") + "\n"
	if got := fx.pmoOK("tree"); got != wantTree {
		t.Fatalf("tree:\n%s\nwant:\n%s", got, wantTree)
	}
	if got := fx.pmoOK("tree", "checkpoint"); got != strings.Join(strings.Split(wantTree, "\n")[3:], "\n") {
		t.Fatalf("tree checkpoint:\n%s", got)
	}
	if got := fx.pmoOK("tree", "--in", fx.f1); got != strings.Join(strings.Split(wantTree, "\n")[:2], "\n")+"\n" {
		t.Fatalf("tree --in:\n%s", got)
	}
	checkShow(t, fx)
	checkListFilters(t, fx)
}

func checkShow(t *testing.T, fx *fixture) {
	out := fx.pmoOK("show", fx.f11)
	for _, want := range []string{
		fx.f11 + "  1.1  feature\n",
		"title:    Push back\n",
		"status:   ✅ verified\n",
		"parent:   " + fx.f1 + "  1  Writing the docs\n",
		"links:\n  blocks  " + fx.f2 + "  2  Keeping the context\n",
		"  delivered-by  " + fx.c1 + "  1  Alpha\n",
		"\nWaits for [[" + fx.f2 + "]] and\n== not an item\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("show lacks %q:\n%s", want, out)
		}
	}
	// the prefix in the body was stored as the full ID, and the escaped line is stored as the format says
	if stored := fx.storeText(); !strings.Contains(stored, "[["+fx.f2+"]]") || !strings.Contains(stored, "\n\\== not an item\n") {
		t.Errorf("body not stored as the format says:\n%s", stored)
	}
	out = fx.pmoOK("show", fx.f2)
	for _, want := range []string{"blocked-by  " + fx.f11 + "  1.1  Push back", "referred by:\n  " + fx.f11 + "  1.1  Push back"} {
		if !strings.Contains(out, want) {
			t.Errorf("show of the target lacks %q:\n%s", want, out)
		}
	}
	out = fx.pmoOK("show", fx.f1)
	if !strings.Contains(out, "children:\n  "+fx.f11+"  1.1  verified  Push back\n") {
		t.Errorf("show of the parent lacks its child:\n%s", out)
	}
}

func checkListFilters(t *testing.T, fx *fixture) {
	if got := fx.pmoOK("list", "--kind", "checkpoint"); strings.Count(got, "\n") != 2 {
		t.Errorf("--kind checkpoint:\n%s", got)
	}
	if got := fx.pmoOK("list", "--status", "idea,agreed", "--kind", "feature"); strings.Count(got, "\n") != 2 {
		t.Errorf("--status idea,agreed --kind feature:\n%s", got)
	}
	if got := fx.pmoOK("list", "--status", "idea", "--status", "verified", "--kind", "feature"); strings.Count(got, "\n") != 2 {
		t.Errorf("a repeated flag:\n%s", got)
	}
	if got := fx.pmoOK("list", "--priority", "P1"); strings.Count(got, "\n") != 1 || !strings.HasPrefix(got, fx.f1) {
		t.Errorf("--priority P1:\n%s", got)
	}
	if got := fx.pmoOK("list", "--in", fx.f1); !strings.HasPrefix(got, fx.f11+"  1.1") || strings.Count(got, "\n") != 1 {
		t.Errorf("--in:\n%s", got)
	}
	if r := fx.pmo("list", "--status", "bogus"); r.code != 1 {
		t.Errorf("an unknown status in a filter: exit %d", r.code)
	}
	// the verified work that lacks a proof; the open work has priorities
	if got := fx.pmoOK("list", "--missing", "priority,proof", "--titles"); got != fx.f11+"  Push back\n" {
		t.Errorf("--missing priority,proof:\n%s", got)
	}
	if got := fx.pmoOK("list", "--missing", "tag", "--count"); got != "1\n" { // a feature group is never counted
		t.Errorf("--missing tag:\n%s", got)
	}
	if r := fx.pmo("list", "--missing", "title"); r.code != 1 || !strings.Contains(r.err, "priority, class, effort, tags, proof") {
		t.Errorf("--missing title: %+v", r)
	}
}

func TestMoveChangesOnlyTheMovedItem(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	more := fx.add("feature", "Third")
	before := fx.storeText()
	out := fx.pmoOK("move", more, "--first")
	if out != more+"  1  Third\n" {
		t.Fatalf("move printed %q", out)
	}
	assertOnlyItemChanged(t, before, fx.storeText(), more)
	if got := fx.pmoOK("list", "--kind", "feature"); !strings.HasPrefix(got, more+"  1  ") {
		t.Fatalf("not first:\n%s", got)
	}
	before = fx.storeText()
	if out := fx.pmoOK("move", more, "--in", fx.f2); out != more+"  2.1  Third\n" {
		t.Fatalf("move --in printed %q", out)
	}
	assertOnlyItemChanged(t, before, fx.storeText(), more)
	fx.pmoOK("move", more, "--after", fx.f1)
	fx.pmoOK("move", more, "--before", fx.f1)
	if got := fx.pmoOK("list", "--kind", "feature"); !strings.HasPrefix(got, more+"  1  ") {
		t.Fatalf("--before did not put it first:\n%s", got)
	}
	fx.pmoOK("move", fx.f11, "--root")
	if got := fx.pmoOK("move", fx.f11, "--last"); !strings.Contains(got, fx.f11+"  4  ") && !strings.Contains(got, "  3  Push back") {
		t.Fatalf("--last: %q", got)
	}
}

// assertOnlyItemChanged checks that the two versions of the store differ only inside one item.
func assertOnlyItemChanged(t *testing.T, before, after, id string) {
	t.Helper()
	itemOf := func(text string) (outside, inside string) {
		parts := strings.Split(text, "\n== ")
		var rest []string
		for _, part := range parts {
			if strings.HasPrefix(part, id+"\n") {
				inside = part
			} else {
				rest = append(rest, part)
			}
		}
		return strings.Join(rest, "\n== "), inside
	}
	ob, ib := itemOf(before)
	oa, ia := itemOf(after)
	if ob != oa {
		t.Errorf("another item changed:\n%s\n---\n%s", ob, oa)
	}
	if ib == ia {
		t.Error("the moved item did not change")
	}
}

func TestPresetRefusals(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	cases := []struct {
		what string
		args []string
		want string
	}{
		{"feature under a checkpoint", []string{"add", "feature", "Xylo", "--in", fx.c1}, "feature may sit"},
		{"checkpoint under a checkpoint", []string{"add", "checkpoint", "Xylo", "--in", fx.c1}, "checkpoint may sit at the root or under module"},
		{"unknown kind", []string{"add", "wizard", "Xylo"}, "kind"},
		{"bad status", []string{"add", "feature", "Xylo", "--status", "bogus"}, "status"},
		{"bad priority", []string{"set", fx.f1, "priority=P9"}, "priority"},
		{"empty title", []string{"set", fx.f1, "title="}, "title is required"},
		{"issue under a feature", []string{"add", "issue", "Xylo", "--in", fx.f1}, "issue may sit"},
		{"delivers from a feature", []string{"link", fx.f1, "delivers", fx.f2}, "delivers links may start only at"},
		{"unknown link type", []string{"link", fx.f1, "loves", fx.f2}, "link type"},
		{"move under itself", []string{"move", fx.f1, "--in", fx.f1}, "under itself"},
		{"move under a descendant", []string{"move", fx.f1, "--in", fx.f11}, "descendants"},
		{"kind change that breaks the tree", []string{"set", fx.f11, "kind=checkpoint"}, "checkpoint may sit"},
		{"unknown reference in a body", []string{"set", fx.f1, "--body", "-"}, "no item has the ID"},
	}
	for _, c := range cases {
		stdin := ""
		if strings.Contains(c.what, "reference") {
			stdin = "see [[zzzzz]]"
		}
		r := fx.pmoIn(stdin, c.args...)
		if r.code != 1 || !strings.Contains(r.err, c.want) {
			t.Errorf("%s: exit %d, stderr %q, want exit 1 mentioning %q", c.what, r.code, r.err, c.want)
		}
		if !failedOnly(r.out, c.want) {
			t.Errorf("%s: stdout must hold only the failure, got %q", c.what, r.out)
		}
	}
	// depth: a feature may reach 3 levels, not 4
	f111 := fx.add("feature", "Level three", "--in", fx.f11)
	if r := fx.pmo("add", "feature", "Level four", "--in", f111); r.code != 1 || !strings.Contains(r.err, "to 3 levels") {
		t.Errorf("depth: exit %d %q", r.code, r.err)
	}
	// nothing the refused commands tried is left in the store
	if got := fx.pmoOK("check"); got != "" {
		t.Errorf("check after refusals: %q", got)
	}
}

func TestLinkAndUnlinkAreIdempotent(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	want := fx.c1 + " delivers " + fx.f11 + "\n"
	if got := fx.pmoOK("link", fx.c1, "delivers", fx.f11); got != want {
		t.Fatalf("link printed %q", got)
	}
	stored := fx.storeText()
	if got := fx.pmoOK("link", fx.c1, "delivers", fx.f11); got != want || fx.storeText() != stored {
		t.Fatal("linking twice must change nothing")
	}
	fx.pmoOK("unlink", fx.c1, "delivers", fx.f11)
	if strings.Contains(fx.storeText(), "link:") {
		t.Fatal("the link is still there")
	}
	fx.pmoOK("unlink", fx.c1, "delivers", fx.f11)
}

func TestRmIsRefusedWhileReferenced(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	fx.pmoOK("link", fx.c1, "delivers", fx.f11)
	fx.pmoIn("see [["+fx.f2+"]]", "set", fx.c2, "--body", "-")

	r := fx.pmo("rm", fx.f1)
	if r.code != 1 || !strings.Contains(r.err, "child  "+fx.f11) {
		t.Fatalf("a parent: exit %d %q", r.code, r.err)
	}
	r = fx.pmo("rm", fx.f11)
	if r.code != 1 || !strings.Contains(r.err, "linked from  "+fx.c1) {
		t.Fatalf("a link target: exit %d %q", r.code, r.err)
	}
	r = fx.pmo("rm", fx.f2)
	if r.code != 1 || !strings.Contains(r.err, "referred to by  "+fx.c2) {
		t.Fatalf("a reference: exit %d %q", r.code, r.err)
	}
	// an item that nothing points at goes, and a link it holds goes with it
	if got := fx.pmoOK("rm", fx.c1); got != "removed "+fx.c1+"  Alpha\n" {
		t.Fatalf("rm printed %q", got)
	}
	// --force removes it anyway and check reports what is left
	fx.pmoOK("rm", "--force", fx.f2)
	r = fx.pmo("check")
	if r.code != 4 || !strings.Contains(r.out, fx.c2+"  missing-ref-target") {
		t.Fatalf("check: exit %d %q", r.code, r.out)
	}
}

func TestIDPrefixes(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	sync := p.add("task", "Sync")
	engine := p.add("task", "Sync engine")
	store := p.add("task", "Store the items")
	p.add("task", "Render docs")
	if sync != "sync" || engine != "sync-engine" || store != "store-the-items" {
		t.Fatalf("ids: %s %s %s", sync, engine, store)
	}
	// the full ID, and a start that fits one item only
	for ref, want := range map[string]string{"store-the-items": store, "store": store, "ren": "render-docs", "STORE": store} {
		if out := p.pmoOK("show", ref); !strings.HasPrefix(out, want+"  ") {
			t.Fatalf("show %s: %q", ref, out)
		}
	}
	// an exact ID wins over a start that also fits another item
	if out := p.pmoOK("show", "sync"); !strings.HasPrefix(out, "sync  ") {
		t.Fatalf("exact ID: %q", out)
	}
	// a start that fits two items fails and lists them
	r := p.pmo("show", "s")
	if r.code != 1 || !strings.Contains(r.err, "fits several items") || strings.Count(r.err, "\n  ") != 3 {
		t.Fatalf("ambiguous: exit %d %q", r.code, r.err)
	}
	// an ID that resembles none lists none, and a slip lists the one it slipped from
	r = p.pmo("show", "zzzzzzz")
	if r.code != 1 || r.err != "pmo: no item has the ID \"zzzzzzz\"\n" {
		t.Fatalf("unknown: exit %d %q", r.code, r.err)
	}
	if r = p.pmo("show", "snyc"); r.code != 1 || r.err != "pmo: close to \"snyc\":\n  sync  1  Sync\nno item has the ID \"snyc\"\n" {
		t.Fatalf("a slip: exit %d %q", r.code, r.err)
	}
}

func TestRenderAndCheck(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	fx.writtenDocs()
	fx.pmoOK("link", fx.c1, "delivers", fx.f11)
	fx.pmoIn("Needs [["+fx.f2[:4]+"]] first.", "set", fx.f11, "--body", "-")
	for _, doc := range []string{"NOTES.md", "PLAIN.md"} {
		if err := os.Remove(filepath.Join(fx.dir, doc)); err != nil {
			t.Fatal(err) // the writes above rendered them
		}
	}
	out := fx.pmoOK("render")
	if out != "wrote  NOTES.md\nwrote  PLAIN.md\nunchanged  1 file\n" {
		t.Fatalf("render printed %q", out)
	}
	if again := fx.pmoOK("render"); again != "unchanged  3 files\n" {
		t.Fatalf("second render printed %q", again)
	}
	if got := fx.pmoOK("render", "--check"); got != "" {
		t.Fatalf("render --check printed %q", got)
	}
	notes := fx.read("NOTES.md")
	for _, want := range []string{"<!-- Generated by pmo", "# Notes", "Read *Push back* and *Keeping the context*."} {
		if !strings.Contains(notes, want) {
			t.Errorf("NOTES.md lacks %q:\n%s", want, notes)
		}
	}
	// a hand edit is caught
	fx.write("NOTES.md", notes+"\nhand edit\n")
	r := fx.pmo("render", "--check")
	if r.code != 4 || r.out != "NOTES.md  out-of-date\n" {
		t.Fatalf("render --check after a hand edit: exit %d %q", r.code, r.out)
	}
	if err := os.Remove(filepath.Join(fx.dir, "PLAIN.md")); err != nil {
		t.Fatal(err)
	}
	if r := fx.pmo("render", "--check"); r.code != 4 || !strings.Contains(r.out, "PLAIN.md  missing") {
		t.Fatalf("missing doc: exit %d %q", r.code, r.out)
	}
	fx.pmoOK("render")
	if fx.read("NOTES.md") != notes {
		t.Error("render must overwrite the hand edit")
	}
}

// check reminds of written docs that are behind the store and says how they get written, and it does not fail for
// them, since the store is sound; render --check is the gate that fails.
func TestCheckRemindsOfDocsBehindTheStore(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	fx.writtenDocs()
	if r := fx.pmo("check"); r.code != 0 || strings.Contains(r.err, "out of date") {
		t.Fatalf("check with current docs: exit %d %q", r.code, r.err)
	}
	fx.write("NOTES.md", fx.read("NOTES.md")+"\nhand edit\n")
	if err := os.Remove(filepath.Join(fx.dir, "PLAIN.md")); err != nil {
		t.Fatal(err)
	}
	r := fx.pmo("check")
	want := "pmo: reminder: a written doc is out of date until `pmo render` writes it again (2): NOTES.md, PLAIN.md\n"
	if r.code != 0 || r.out != "" || !strings.Contains(r.err, want) {
		t.Fatalf("check with docs behind: exit %d %q %q", r.code, r.out, r.err)
	}
	fx.pmoOK("render")
	if r := fx.pmo("check"); strings.Contains(r.err, "out of date") {
		t.Fatalf("check after render: %q", r.err)
	}
}

func TestRenameTouchesOneLineOfTheStoreAndEveryDoc(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	fx.writtenDocs()
	fx.pmoOK("link", fx.c1, "delivers", fx.f11)
	fx.pmoOK("link", fx.f11, "blocks", fx.f2)
	fx.pmoIn("Back in [["+fx.f11+"]].", "set", fx.f2, "--body", "-")
	fx.pmoIn("Part of [["+fx.f11+"]].", "set", fx.c2, "--body", "-")
	fx.pmoInOK("Part of [["+fx.f11+"]].", "add", "doc", "Other", "--id", "other", "--path", "docs/other.md", "--body", "-")
	fx.pmoOK("render")
	storeBefore, notesBefore, otherBefore := fx.storeText(), fx.read("NOTES.md"), fx.read("docs/other.md")

	fx.pmoOK("set", fx.f11, "title=Pushing back")
	fx.pmoOK("render")

	// project.pmo changed in exactly one place
	var changed []string
	oldLines, newLines := strings.Split(storeBefore, "\n"), strings.Split(fx.storeText(), "\n")
	if len(oldLines) != len(newLines) {
		t.Fatalf("line counts differ: %d vs %d", len(oldLines), len(newLines))
	}
	for i := range oldLines {
		if oldLines[i] != newLines[i] {
			changed = append(changed, oldLines[i]+" -> "+newLines[i])
		}
	}
	if len(changed) != 1 || changed[0] != "title: Push back -> title: Pushing back" {
		t.Fatalf("changed lines: %v", changed)
	}
	// every doc that mentions it changed, and none keeps the old name
	for name, old := range map[string]string{"NOTES.md": notesBefore, "docs/other.md": otherBefore} {
		nu := fx.read(name)
		if nu == old || strings.Contains(nu, "Push back") || !strings.Contains(nu, "Pushing back") {
			t.Errorf("%s was not renamed throughout:\n%s", name, nu)
		}
	}
	for _, name := range []string{"NOTES.md", "docs/other.md"} {
		if !strings.Contains(fx.read(name), "Pushing back") {
			t.Errorf("the reference in %s did not follow:\n%s", name, fx.read(name))
		}
	}
}

func TestUsageAndFailureCodes(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	for _, c := range []struct {
		args []string
		code int
	}{
		{nil, 2},
		{[]string{"frobnicate"}, 2},
		{[]string{"add"}, 2},
		{[]string{"add", "feature"}, 2},
		{[]string{"add", "feature", "T", "--nope"}, 2},
		{[]string{"add", "feature", "T", "--before", "a", "--after", "b"}, 2},
		{[]string{"set"}, 2},
		{[]string{"set", "abc"}, 2},
		{[]string{"set", "abc", "title"}, 2},
		{[]string{"move", "abc"}, 2},
		{[]string{"link", "a", "b"}, 2},
		{[]string{"show"}, 2},
		{[]string{"list", "extra"}, 2},
		{[]string{"merge-file", "a"}, 2},
		{[]string{"show", "nothing"}, 1},
		{[]string{"help"}, 0},
		{[]string{"version"}, 0},
	} {
		if r := p.pmo(c.args...); r.code != c.code {
			t.Errorf("pmo %v: exit %d, want %d (stderr %q)", c.args, r.code, c.code, r.err)
		}
	}
	// no store
	empty := t.TempDir()
	r := run(empty, "", pmoBin, "list")
	if r.code != 1 || !strings.Contains(r.err, "project.pmo") {
		t.Errorf("no store: exit %d %q", r.code, r.err)
	}
	// -C finds the store from elsewhere, and a store is found from a subdirectory
	if out := run(empty, "", pmoBin, "-C", p.dir, "list"); out.code != 0 {
		t.Errorf("-C: %d %q", out.code, out.err)
	}
	sub := filepath.Join(p.dir, "a", "b")
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	if r := run(sub, "", pmoBin, "list"); r.code != 0 {
		t.Errorf("from a subdirectory: %d %q", r.code, r.err)
	}
	// a build that is not a release names the commit it was built from
	if r := p.pmo("version"); !devVersion.MatchString(r.out) {
		t.Errorf("version: %q", r.out)
	}
}

func TestStoreOfUnknownFormatIsRefused(t *testing.T) {
	skipIfPacked(t, "uses a fixed text fixture in either run")
	t.Parallel()
	p := newProject(t)
	// a store of a format this pmo does not know is refused
	p.write("project.pmo", "pmo 3\n")
	if r := p.pmo("list"); r.code != 1 || !strings.Contains(r.err, "unsupported format version") {
		t.Errorf("version 3: %d %q", r.code, r.err)
	}
	if r := p.pmo("add", "feature", "T"); r.code != 1 {
		t.Errorf("add on version 3: %d", r.code)
	}
}

func TestJSONOutputs(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	fx.pmoOK("link", fx.c1, "delivers", fx.f11)
	for _, args := range [][]string{
		{"list", "--json"},
		{"tree", "--json"},
		{"show", fx.f11, "--json"},
		{"check", "--json"},
		{"render", "--json"},
		{"version", "--json"},
		{"link", fx.c1, "delivers", fx.f11, "--json"},
		{"--json", "list"},
		{"set", fx.f2, "summary=s", "--json"},
		{"move", fx.f2, "--first", "--json"},
		{"add", "task", "Task one", "--json"},
	} {
		out := fx.pmoOK(args...)
		var v any
		if err := json.Unmarshal([]byte(out), &v); err != nil || strings.Count(out, "\n") != 1 {
			t.Errorf("pmo %v: not one JSON value: %q (%v)", args, out, err)
		}
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(fx.pmoOK("list", "--json")), &rows); err != nil || len(rows) != 6 {
		t.Fatalf("list --json: %v, %d rows", err, len(rows))
	}
	found := false
	for _, r := range rows {
		if r["title"] == "Writing the docs" {
			found = r["id"] == fx.f1 && r["number"] == "2" && r["status"] == "idea" && r["priority"] == "P1"
		}
	}
	if !found {
		t.Errorf("rows: %v", rows)
	}
	if got := fx.pmoOK("check", "--json"); got != "[]\n" {
		t.Errorf("check --json on a clean store: %q", got)
	}
}

func TestBodyFromFileAndStdin(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	fx.write("body.md", "from a file\n\n\n")
	fx.pmoOK("set", fx.f1, "--body", "@body.md")
	if out := fx.pmoOK("show", fx.f1); !strings.HasSuffix(out, "\nfrom a file\n") {
		t.Fatalf("%q", out)
	}
	id := fx.add("feature", "With body", "--body", "-", "--before", fx.f1, "--summary", "s")
	if id == "" {
		t.Fatal("no id")
	}
	fx.pmoOK("set", fx.f1, "--body", "-") // empty stdin clears the body
	if strings.Contains(fx.storeText(), "from a file") {
		t.Fatal("body not cleared")
	}
}

func TestParallelAddsAllLand(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	var cmds []*cmdRun
	for i := range 20 {
		cmds = append(cmds, startPmo(p.dir, "add", "task", "Parallel "+strings.Repeat("x", i)))
	}
	for _, c := range cmds {
		if r := c.wait(); r.code != 0 {
			t.Fatalf("a parallel add failed: exit %d %s", r.code, r.err)
		}
	}
	list := p.pmoOK("list")
	if n := strings.Count(list, "\n"); n != 20 {
		t.Fatalf("%d items landed, want 20:\n%s", n, list)
	}
	if got := p.pmoOK("check"); got != "" {
		t.Fatalf("check: %q", got)
	}
}

func storeWithRanks(ranks ...string) string {
	text := "pmo 1\n"
	for i, r := range ranks {
		id := string(rune('a'+i)) + "0000"
		text += "\n== " + id + "\nkind: feature\n\ntitle: Item " + string(rune('A'+i)) + "\n\nstatus: idea\n\nrank: " + r + "\n"
	}
	return text
}

func titles(list string) string {
	var out []string
	for line := range strings.SplitSeq(strings.TrimSpace(list), "\n") {
		out = append(out, line[strings.LastIndex(line, "Item ")+5:])
	}
	return strings.Join(out, "")
}

func TestPlacingAmongEqualAndCrowdedRanks(t *testing.T) {
	skipIfPacked(t, "uses a fixed text fixture in either run")
	t.Parallel()
	cases := []struct {
		what  string
		ranks []string
		args  []string
		want  string
	}{
		{"equal ranks, after the first", []string{"m", "m", "m"}, []string{"--after", "a0000"}, "ANBC"},
		{"equal ranks, before the last", []string{"m", "m", "m"}, []string{"--before", "c0000"}, "ABNC"},
		{"no room between neighbours", []string{"a", "a0"}, []string{"--after", "a0000"}, "ANB"},
		{"no room before the first", []string{"0", "1"}, []string{"--before", "a0000"}, "NAB"},
		{"hand-written ranks, last", []string{"zzzz", "a"}, nil, "BAN"},
	}
	for _, c := range cases {
		p := &project{t: t, dir: t.TempDir()}
		p.write("project.pmo", storeWithRanks(c.ranks...))
		p.pmoOK(append([]string{"add", "feature", "Item N"}, c.args...)...)
		if got := titles(p.pmoOK("list")); got != c.want {
			t.Errorf("%s: order %s, want %s", c.what, got, c.want)
		}
		if got := p.pmoOK("check"); got != "" {
			t.Errorf("%s: check: %q", c.what, got)
		}
	}
}
