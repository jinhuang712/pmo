package e2e

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// bigProject has 150 features with long titles, so that its tree is past the 8 KB that text is cut at.
func bigProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	var b strings.Builder
	for i := range 150 {
		fmt.Fprintf(&b, "add feature \"Feature number %03d that has a title long enough to fill a line of the tree\" --id f%03d\n", i, i)
	}
	p.pmoInOK(b.String(), "batch")
	return p
}

// A tree past 8 KB is cut at the end of a line, and its last line on stdout says what was left out and the flags
// that print the next page and all of it. The pages hold the whole text, and --json is never cut.
func TestTreeIsCutAt8KBAndSaysHowToReadTheRest(t *testing.T) {
	t.Parallel()
	p := bigProject(t).inProcess()
	whole := p.pmoOK("tree", "--whole")
	if len(whole) < 8192+4096 {
		t.Fatalf("the tree is only %d bytes", len(whole))
	}
	var pages strings.Builder
	for page := 1; ; page++ {
		out := p.pmoOK("tree", "--page", fmt.Sprint(page))
		if len(out) > 8192+400 {
			t.Fatalf("page %d is %d bytes", page, len(out))
		}
		text, note, cut := strings.Cut(out, "pmo: cut at 8 KB; left out: ")
		pages.WriteString(text)
		if !cut {
			break
		}
		next := fmt.Sprintf("`pmo tree --page %d` prints the next 8 KB, and `pmo tree --whole` all of it\n", page+1)
		if !strings.HasSuffix(note, next) || !strings.Contains(note, " items: f") {
			t.Fatalf("page %d ends %q", page, note)
		}
	}
	if pages.String() != whole {
		t.Error("the pages together are not the whole tree")
	}
	if first := p.pmoOK("tree"); !strings.HasPrefix(first, pages.String()[:8000]) {
		t.Error("the tree with no flag is not its first page")
	}
	var nodes []any
	if err := json.Unmarshal([]byte(p.pmoOK("tree", "--json")), &nodes); err != nil || len(nodes) != 150 {
		t.Errorf("--json: %d nodes, %v", len(nodes), err)
	}
	if r := p.pmo("tree", "--page", "99"); r.code != 2 || !strings.Contains(r.err, "past the end") {
		t.Errorf("a page past the end: exit %d %q", r.code, r.err)
	}
	if r := p.pmo("tree", "--page", "2", "--whole"); r.code != 2 {
		t.Errorf("--page with --whole: exit %d", r.code)
	}
}

// A show of a body past 8 KB says which item the cut fell in and which items it left out.
func TestShowIsCutAt8KBAndNamesWhatIsLeftOut(t *testing.T) {
	t.Parallel()
	p := bigProject(t)
	body := strings.Repeat("A line of the body that is long enough to count.\n", 300)
	p.pmoIn(body, "set", "f000", "--body", "-")
	out := p.pmoOK("show", "f000", "f001")
	want := "the rest of f000 and 1 item: f001; `pmo show f000 f001 --page 2` prints the next 8 KB, and `pmo show f000 f001 --whole` all of it\n"
	if !strings.HasSuffix(out, want) {
		t.Errorf("show ends:\n%s", out[max(0, len(out)-300):])
	}
	if whole := p.pmoOK("show", "f000", "f001", "--whole"); !strings.Contains(whole, body) || strings.Contains(whole, "pmo: cut") {
		t.Error("--whole did not print the whole body")
	}
}

func TestPlainReadContinuesWithoutDisclosingReferences(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`add doc Notes --id private-doc --path NOTES.md
add checkpoint "First release" --id private-stop
add checkpoint "First release" --id other-stop
add task Trial --id private-task
link private-stop delivers private-task
`, "batch")
	p.pmoInOK(strings.Repeat("A line of the body.\n", 450)+"Last line.", "set", "private-stop", "--body", "-")
	plain := func(args ...string) string {
		t.Helper()
		r := p.pmo(append(args, "--no-ids")...)
		if r.code != 0 || strings.Contains(r.out+r.err, "private-") {
			t.Fatalf("plain %v: %+v", args, r)
		}
		return r.out
	}
	if !strings.Contains(plain("docs"), "NOTES.md") || !strings.Contains(p.pmoOK("docs"), "[private-doc]") {
		t.Fatal("expected the document in both listings and a reference in the ordinary one")
	}
	first := plain("show", "private-stop")
	if !strings.Contains(first, "«First release»") || !strings.Contains(first, "--page 2") ||
		!strings.Contains(plain("show", "private-stop", "--page", "2"), "Last line.") {
		t.Fatal("the continuation did not reach the same item")
	}
	if r := p.pmo("show", "private-stop"); !strings.Contains(r.out, "pmo show private-stop --page 2") || !strings.Contains(r.err, "--from private-stop") {
		t.Fatal("ordinary read lost its follow-up commands")
	}
}
