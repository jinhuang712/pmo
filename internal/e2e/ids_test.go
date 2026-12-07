package e2e

import (
	"slices"
	"strings"
	"testing"
)

func TestIDsAreMadeFromTitles(t *testing.T) {
	p := newProject(t)
	cases := []struct{ title, id string }{
		{"Push back", "push-back"},
		{"  Writing the docs, with you!  ", "writing-the-docs-with-you"},
		{"What's this -- really? (v2)", "what-s-this-really-v2"},
		{"UPPER Case", "upper-case"},
		{"a very long title that goes on and on and on forever", "a-very-long-title-that-goes-on-and-on"},
		{strings.Repeat("y", 50), strings.Repeat("y", 40)},
	}
	for _, c := range cases {
		if got := p.add("task", c.title); got != c.id {
			t.Errorf("title %q gave %q, want %q", c.title, got, c.id)
		}
	}
	if line := p.pmoOK("add", "task", "Plain one"); line != "plain-one  idea  Plain one\n" {
		t.Errorf("add printed %q", line)
	}
}

func TestIDThatCannotBeMadeOrIsTakenFailsAndNamesTheHolder(t *testing.T) {
	p := newProject(t)
	p.add("task", "Push back")
	count := func() int { return strings.Count(p.pmoOK("list"), "\n") }
	for _, title := range []string{"文档", "2nd pass", "A", "!!!"} {
		r := p.pmo("add", "task", title)
		if r.code != 1 || !strings.Contains(r.err, "--id") || r.out != "" {
			t.Errorf("title %q: exit %d, stdout %q, stderr %q", title, r.code, r.out, r.err)
		}
	}
	// the same ID from another title: no counter is added, and the holder is named
	r := p.pmo("add", "task", "Push-back!")
	if r.code != 1 || !strings.Contains(r.err, `"push-back" is taken by "Push back" (push-back)`) || !strings.Contains(r.err, "--id") {
		t.Errorf("taken: exit %d %q", r.code, r.err)
	}
	if count() != 1 {
		t.Error("a failed add must leave nothing behind")
	}
	// --id: valid, invalid, taken
	if got := p.add("task", "Push-back!", "--id", "push-back-2"); got != "push-back-2" {
		t.Errorf("--id gave %q", got)
	}
	if got := p.add("task", "文档", "--id", "docs"); got != "docs" {
		t.Errorf("--id for a title with no letters gave %q", got)
	}
	for _, bad := range []string{"Bad_Id", "x", "-x", "x-", "x--y", "1x", strings.Repeat("a", 41)} {
		if r := p.pmo("add", "task", "Ok title", "--id", bad); r.code != 1 || !strings.Contains(r.err, "--id") {
			t.Errorf("--id %q: exit %d %q", bad, r.code, r.err)
		}
	}
	if r := p.pmo("add", "task", "Another", "--id", "push-back"); r.code != 1 || !strings.Contains(r.err, `taken by "Push back"`) {
		t.Errorf("--id taken: exit %d %q", r.code, r.err)
	}
	// a former ID counts as taken too
	p.pmoOK("rename", "push-back", "pushing-back")
	r = p.pmo("add", "task", "Push back")
	if r.code != 1 || !strings.Contains(r.err, `a former ID of "Push back" (pushing-back)`) {
		t.Errorf("former ID taken: exit %d %q", r.code, r.err)
	}
}

// renameFixture has a tree with every kind of pointer to one item, push-back.
type renameFixture struct {
	*project
}

func newRenameFixture(t *testing.T) *renameFixture {
	p := newProject(t)
	p.add("feature", "Writing the docs")
	p.add("feature", "Push back", "--in", "writing-the-docs")
	p.add("feature", "Keeping the context")
	p.add("checkpoint", "Alpha")
	p.pmoOK("link", "alpha", "delivers", "push-back")
	p.pmoOK("link", "push-back", "blocks", "keeping-the-context")
	p.pmoIn("Needs [[push-back]] first, but `[[push-back]]` in code stays.\n", "set", "keeping-the-context", "--body", "-")
	p.add("task", "Child task", "--in", "push-back")
	return &renameFixture{p}
}

// changedLines returns the lines that are in one text and not in the other, as multisets.
func changedLines(before, after string) (removed, added []string) {
	count := map[string]int{}
	for l := range strings.SplitSeq(before, "\n") {
		count[l]++
	}
	for l := range strings.SplitSeq(after, "\n") {
		if count[l] > 0 {
			count[l]--
		} else {
			added = append(added, l)
		}
	}
	for l, n := range count {
		for range n {
			removed = append(removed, l)
		}
	}
	slices.Sort(removed)
	return removed, added
}

func TestRenameChangesOnlyTheLinesThatNameTheItem(t *testing.T) {
	fx := newRenameFixture(t)
	before := fx.read("project.pmo")
	out := fx.pmoOK("rename", "push-back", "pushing-back")
	if out != "push-back -> pushing-back  Push back\n" {
		t.Fatalf("printed %q", out)
	}
	after := fx.read("project.pmo")
	removed, added := changedLines(before, after)
	wantRemoved := []string{"== push-back", "link: blocks keeping-the-context", "parent: push-back", "link: delivers push-back", "Needs [[push-back]] first, but `[[push-back]]` in code stays."}
	// the rename touches only lines that name the item
	for _, l := range removed {
		if l != "" && !strings.Contains(l, "push-back") {
			t.Errorf("a line that does not name the item changed: %q", l)
		}
	}
	for _, l := range added {
		if l != "" && !strings.Contains(l, "pushing-back") && l != "was: push-back" {
			t.Errorf("an unexpected new line: %q", l)
		}
	}
	for _, want := range []string{"== push-back", "parent: push-back", "link: delivers push-back"} {
		if !slices.Contains(removed, want) {
			t.Errorf("expected %q to be rewritten; removed: %v (want among %v)", want, removed, wantRemoved)
		}
	}
	for _, want := range []string{"== pushing-back", "parent: pushing-back", "link: delivers pushing-back", "was: push-back",
		"Needs [[pushing-back]] first, but `[[push-back]]` in code stays."} {
		if !slices.Contains(added, want) {
			t.Errorf("expected new line %q; added: %v", want, added)
		}
	}
	if got := fx.pmoOK("check"); got != "" {
		t.Errorf("check: %q", got)
	}
	// every doc follows in the same step
	fx.pmoOK("render", "--check")
	features := fx.read("FEATURES.md")
	if strings.Contains(features, "(#push-back)") || strings.Contains(features, `id="push-back"`) || !strings.Contains(features, `<a id="pushing-back"></a>`) {
		t.Errorf("FEATURES.md did not follow:\n%s", features)
	}
	if !strings.Contains(features, "Needs [2 Keeping the context]") && !strings.Contains(fx.read("ROADMAP.md"), "FEATURES.md#pushing-back") {
		t.Errorf("ROADMAP.md did not follow:\n%s", fx.read("ROADMAP.md"))
	}
	if !strings.Contains(features, "`[[push-back]]` in code stays") {
		t.Error("a reference in code must stay as it was")
	}
}

func TestOldIDsKeepWorkingAfterARename(t *testing.T) {
	fx := newRenameFixture(t)
	fx.pmoOK("rename", "push-back", "pushing-back")
	if out := fx.pmoOK("show", "push-back"); !strings.HasPrefix(out, "pushing-back  ") || !strings.Contains(out, "was:      push-back") {
		t.Errorf("show by the old ID:\n%s", out)
	}
	if out := fx.pmoOK("link", "keeping-the-context", "relates", "push-back"); out != "keeping-the-context relates pushing-back\n" {
		t.Errorf("link printed %q", out)
	}
	if out := fx.pmoOK("add", "feature", "Second child", "--in", "push-back"); !strings.HasPrefix(out, "second-child") {
		t.Errorf("add --in: %q", out)
	}
	if out := fx.pmoOK("list", "--in", "push-back"); strings.Count(out, "\n") != 2 {
		t.Errorf("list --in the old ID:\n%s", out)
	}
	fx.pmoIn("A new body mentions [[push-back]].", "set", "alpha", "--body", "-")
	stored := fx.read("project.pmo")
	if !strings.Contains(stored, "A new body mentions [[pushing-back]].") || strings.Contains(stored, "A new body mentions [[push-back]]") {
		t.Errorf("a reference written with the old ID must be stored with the new one:\n%s", stored)
	}
	if !strings.Contains(stored, "link: relates pushing-back") || !strings.Contains(stored, "parent: pushing-back") {
		t.Errorf("pointers not stored with the new ID:\n%s", stored)
	}
	fx.pmoOK("render", "--check")
	if got := fx.pmoOK("check"); got != "" {
		t.Errorf("check: %q", got)
	}
}

func TestRenameForgetBackAndRefusals(t *testing.T) {
	fx := newRenameFixture(t)
	// --forget keeps no former ID
	fx.pmoOK("rename", "--forget", "keeping-the-context", "context")
	if strings.Contains(fx.read("project.pmo"), "was: keeping-the-context") {
		t.Error("--forget must keep no former ID")
	}
	if r := fx.pmo("show", "keeping-the-context"); r.code != 1 {
		t.Errorf("the forgotten name must not resolve: exit %d", r.code)
	}
	if got := fx.pmoOK("check"); got != "" {
		t.Errorf("pointers must follow a forgetting rename: %q", got)
	}
	// renaming back to a former ID removes it from the list
	fx.pmoOK("rename", "push-back", "pushing-back")
	if !strings.Contains(fx.read("project.pmo"), "was: push-back") {
		t.Fatal("no former ID after a rename")
	}
	if out := fx.pmoOK("rename", "pushing-back", "push-back"); out != "pushing-back -> push-back  Push back\n" {
		t.Errorf("rename back printed %q", out)
	}
	stored := fx.read("project.pmo")
	if strings.Contains(stored, "was: push-back") || !strings.Contains(stored, "was: pushing-back") {
		t.Errorf("former IDs after renaming back:\n%s", stored)
	}
	// refusals
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"rename", "push-back", "Bad_Id"}, "2 to 40 characters"},
		{[]string{"rename", "push-back", "x"}, "2 to 40 characters"},
		{[]string{"rename", "push-back", "alpha"}, `taken by "Alpha"`},
		{[]string{"rename", "push-back", "push-back"}, "already the ID"},
		{[]string{"rename", "alpha", "pushing-back"}, `a former ID of "Push back"`},
		{[]string{"rename", "nothing-here", "fine-name"}, "no item has the ID"},
	} {
		r := fx.pmo(c.args...)
		if r.code != 1 || !strings.Contains(r.err, c.want) || r.out != "" {
			t.Errorf("%v: exit %d %q, want a failure mentioning %q", c.args, r.code, r.err, c.want)
		}
	}
	if r := fx.pmo("rename", "push-back"); r.code != 2 {
		t.Errorf("a missing argument is exit 2, got %d", r.code)
	}
}

func TestCheckReportsAFormerIDThatIsAlsoAnID(t *testing.T) {
	p := newProject(t)
	p.add("task", "First one")
	p.add("task", "Second one")
	// two items that claim each other's names, as a bad merge could leave them
	text := p.read("project.pmo")
	text = strings.Replace(text, "rank: i\n", "rank: i\n\nwas: second-one\n", 1)
	p.write("project.pmo", text)
	r := p.pmo("check")
	if r.code != 4 || !strings.Contains(r.out, "former-id-taken") {
		t.Errorf("check: exit %d %q", r.code, r.out)
	}
	// the ID wins when a command names it
	if out := p.pmoOK("show", "second-one"); !strings.HasPrefix(out, "second-one  ") {
		t.Errorf("show:\n%s", out)
	}
}
