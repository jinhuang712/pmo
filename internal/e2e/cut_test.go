package e2e

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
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

// boneInPlace ends the line of a show that was cut.
const boneInPlace = "; `--bone` in place of `--whole` prints the size and first line of each part\n"

// A show of a body past 8 KB says which item the cut fell in and which items it left out.
func TestShowIsCutAt8KBAndNamesWhatIsLeftOut(t *testing.T) {
	t.Parallel()
	p := bigProject(t)
	body := strings.Repeat("A line of the body that is long enough to count.\n", 300)
	p.pmoIn(body, "set", "f000", "--body", "-")
	out := p.pmoOK("show", "f000", "f001")
	want := "the rest of f000 and 1 item: f001; `pmo show f000 f001 --page 2` prints the next 8 KB, and `pmo show f000 f001 --whole` all of it" +
		"" + boneInPlace
	if !strings.HasSuffix(out, want) {
		t.Errorf("show ends:\n%s", out[max(0, len(out)-400):])
	}
	// A read that asks for named parts, or for the skeleton, has no use for the skeleton.
	for _, args := range [][]string{{"show", "f000", "--select", "body"}, {"tree"}} {
		if out := p.pmoOK(args...); !strings.HasSuffix(out, "--whole` all of it\n") {
			t.Errorf("%v ends:\n%s", args, out[max(0, len(out)-300):])
		}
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
	if !strings.Contains(first, "«First release»") || !strings.Contains(first, "--page 2") || !strings.HasSuffix(first, boneInPlace) ||
		!strings.Contains(plain("show", "private-stop", "--page", "2"), "Last line.") {
		t.Fatal("the continuation did not reach the same item")
	}
	if r := p.pmo("show", "private-stop"); !strings.Contains(r.out, "pmo show private-stop --page 2") || !strings.Contains(r.err, "--from private-stop") {
		t.Fatal("ordinary read lost its follow-up commands")
	}
}

func collectPages(t *testing.T, p *project, wantCode int, args ...string) (string, int) {
	t.Helper()
	var pages strings.Builder
	count := 0
	for page := 1; ; page++ {
		call := append(append([]string(nil), args...), "--page", fmt.Sprint(page))
		r := p.pmo(call...)
		if r.code != wantCode {
			t.Fatalf("page %d (%v): exit %d (want %d), stderr %q", page, call, r.code, wantCode, r.err)
		}
		if len(r.out) > 8192+400 {
			t.Fatalf("page %d is %d bytes", page, len(r.out))
		}
		text, _, cut := strings.Cut(r.out, "pmo: cut at 8 KB; left out: ")
		pages.WriteString(text)
		count++
		if !cut {
			break
		}
	}
	return pages.String(), count
}

func TestListIsCutAt8KBAndContinuesInOrder(t *testing.T) {
	t.Parallel()
	p := bigProject(t).inProcess()
	whole := p.pmoOK("list", "--whole")
	if len(whole) < 8192+4096 {
		t.Fatalf("list is only %d bytes", len(whole))
	}
	joined, pageCount := collectPages(t, p, 0, "list")
	if pageCount < 2 || joined != whole {
		t.Fatalf("list pages=%d joined!=whole", pageCount)
	}
	if first := p.pmoOK("list"); !strings.Contains(first, "`pmo list --page 2` prints the next 8 KB, and `pmo list --whole` all of it") {
		t.Errorf("default list missing cut note:\n%s", first[max(0, len(first)-250):])
	}
	groupedWhole := p.pmoOK("list", "--by", "status", "--whole")
	groupedJoined, gPages := collectPages(t, p, 0, "list", "--by", "status")
	if gPages < 2 || groupedJoined != groupedWhole {
		t.Errorf("grouped list pages=%d joined!=whole", gPages)
	}
	var rows []any
	if err := json.Unmarshal([]byte(p.pmoOK("list", "--json")), &rows); err != nil || len(rows) != 150 {
		t.Errorf("list --json: %d rows, %v", len(rows), err)
	}
	if r := p.pmo("list", "--page", "99"); r.code != 2 || !strings.Contains(r.err, "past the end") {
		t.Errorf("list past end: %+v", r)
	}
	if r := p.pmo("list", "--page", "2", "--whole"); r.code != 2 {
		t.Errorf("list --page --whole: %+v", r)
	}
}

func TestDeliveryReportIsCutAt8KBAndKeepsExitCode(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	var b strings.Builder
	b.WriteString("add checkpoint \"Big release checkpoint\" --id big-cp\n")
	for i := range 120 {
		fmt.Fprintf(&b, "add feature \"Delivery feature %03d with a title long enough to fill a delivery report line\" --id df%03d\n", i, i)
		fmt.Fprintf(&b, "plan df%03d --in big-cp\n", i)
	}
	p.pmoInOK(b.String(), "batch")

	whole := p.pmo("check", "big-cp", "--delivery", "--whole")
	if whole.code != 4 || len(whole.out) < 8192+2048 || strings.Contains(whole.out, "pmo: cut") {
		t.Fatalf("whole delivery: code=%d len=%d", whole.code, len(whole.out))
	}
	joined, pageCount := collectPages(t, p, 4, "check", "big-cp", "--delivery")
	if pageCount < 2 || joined != whole.out {
		t.Fatalf("delivery pages=%d joined!=whole", pageCount)
	}
	first := p.pmo("check", "big-cp", "--delivery")
	if first.code != 4 || !strings.Contains(first.out, "`pmo check big-cp --delivery --page 2`") {
		t.Errorf("first delivery page: code=%d tail=%q", first.code, first.out[max(0, len(first.out)-250):])
	}
	fullWhole := p.pmo("check", "big-cp", "--delivery", "--full", "--whole")
	fullJoined, fullPages := collectPages(t, p, 4, "check", "big-cp", "--delivery", "--full")
	if fullWhole.code != 4 || fullPages < 2 || fullJoined != fullWhole.out {
		t.Errorf("delivery --full pages=%d joined!=whole", fullPages)
	}
	rawJSON := p.pmo("check", "big-cp", "--delivery", "--json")
	var parsed map[string]any
	if rawJSON.code != 4 || json.Unmarshal([]byte(rawJSON.out), &parsed) != nil {
		t.Errorf("delivery --json: code=%d len=%d", rawJSON.code, len(rawJSON.out))
	}
	if r := p.pmo("check", "big-cp", "--delivery", "--page", "99"); r.code != 2 || !strings.Contains(r.err, "past the end") {
		t.Errorf("delivery past end: %+v", r)
	}
}

func TestCutPreservesUTF8OnOversizedLineAndSeparatesFooter(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	// Make a single body line over 8 KB filled with 2-byte UTF-8 middle dots so byte 8192 falls mid-rune.
	longLine := "a" + strings.Repeat("·", 5000)
	p.pmoInOK("add feature \"Wide\" --id wide\n", "batch")
	p.pmoInOK(longLine, "set", "wide", "--body", "-")

	p1 := p.pmoOK("show", "wide", "--page", "1")
	p2 := p.pmoOK("show", "wide", "--page", "2")
	if !utf8.ValidString(p1) || !utf8.ValidString(p2) {
		t.Fatalf("split oversized line produced invalid UTF-8: p1Valid=%v p2Valid=%v", utf8.ValidString(p1), utf8.ValidString(p2))
	}
	if !strings.Contains(p1, "\npmo: cut at 8 KB;") {
		t.Errorf("footer was attached to content instead of starting on its own line:\n%q", p1[max(0, len(p1)-200):])
	}
}

func TestPaginationAndLimitValidationIsUniform(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK("add feature \"One\" --id one\n", "batch")
	for _, args := range [][]string{
		{"list", "--count", "--page", "9"},
		{"list", "--count", "--page", "0"},
		{"list", "--count", "--whole", "--page", "2"},
		{"list", "--whole", "--page", "1"},
		{"list", "--json", "--whole", "--page", "2"},
		{"tree", "--count", "--page", "2"},
		{"check", "--reminders", "--json", "--whole", "--page", "2"},
		{"find", "One", "--whole", "--limit="},
	} {
		if r := p.pmo(args...); r.code != 2 {
			t.Errorf("%v: exit %d (want 2), err=%q", args, r.code, r.err)
		}
	}
	if r := p.pmo("summary", "--page", "99"); r.code != 2 || strings.Contains(r.err, "pmo: hint:") || strings.Contains(r.err, "pmo: note:") {
		t.Errorf("failed summary should not emit hints or notes: %+v", r)
	}
}
