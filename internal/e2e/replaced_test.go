package e2e

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// replacedProject has a decision and a design rule that a later one replaces, a feature that the old decision shapes,
// a chain, two rules that replace one, and two decisions that replace each other.
func replacedProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add feature Export --id export --status agreed
add decision "Keep files on disk" --id keep-files
add decision "Keep data in memory" --id keep-memory
link keep-memory replaces keep-files
link keep-files shapes export
add design "Temporary files are allowed" --id temp-files --scope internal/export/
add design "Use memory only" --id memory-only --scope internal/export/
link memory-only replaces temp-files
add design "Old naming" --id naming-1
add design "Newer naming" --id naming-2
add design "Newest naming" --id naming-3
link naming-2 replaces naming-1
link naming-3 replaces naming-2
add decision "Loop one" --id loop-a
add decision "Loop two" --id loop-b
link loop-a replaces loop-b
link loop-b replaces loop-a
`, "batch")
	return p
}

// A replaced decision or design rule stays a record that every read can find, and no read offers it as current
// guidance: the summary leaves it out of what to follow, list, tree and show name what replaced it and what is current
// now, tree --full leaves its text out, a link to it says so, and check reminds of a chain that loops or forks.
func TestAReplacedRuleIsFoundAndNeverOfferedAsCurrent(t *testing.T) {
	t.Parallel()
	p := replacedProject(t)
	if got := p.pmoOK("summary"); !strings.Contains(got, "  design: 2 to follow (1 scoped; 3 replaced, left out; use --titles, --tag, or --for <path>)") {
		t.Errorf("summary:\n%s", got)
	}
	tree := p.pmoOK("tree", "design", "--full")
	for _, want := range []string{
		"Temporary files are allowed  replaced by memory-only  [temp-files]",
		"Old naming  replaced by naming-2, now naming-3  [naming-1]",
		"Newer naming  replaced by naming-3  [naming-2]",
		"Use memory only  [memory-only]",
	} {
		if !strings.Contains(tree, want) {
			t.Errorf("tree design --full has no %q:\n%s", want, tree)
		}
	}
	if got := p.pmoOK("list", "decision", "--titles"); !strings.Contains(got, "keep-files  Keep files on disk  replaced by keep-memory\n") ||
		!strings.Contains(got, "loop-a  Loop one  replaced by loop-b, in a loop that leaves no current guidance\n") {
		t.Errorf("list:\n%s", got)
	}
	if got := p.pmoOK("show", "export"); !strings.Contains(got, "shaped-by  keep-files  1  Keep files on disk  replaced by keep-memory\n") {
		t.Errorf("a link to a replaced decision:\n%s", got)
	}
	if got := p.pmoOK("show", "naming-1"); !strings.Contains(got, "replaced: by naming-2, now naming-3\n") {
		t.Errorf("show of a replaced rule:\n%s", got)
	}
	if got := p.pmoOK("find", "files"); !strings.Contains(got, "keep-files  decision  Keep files on disk  replaced by keep-memory\n") {
		t.Errorf("find:\n%s", got)
	}
	if got := p.pmoOK("--no-ids", "show", "export"); !strings.Contains(got, "shaped-by  Keep files on disk  replaced by Keep data in memory\n") {
		t.Errorf("without IDs:\n%s", got)
	}
	if got := p.pmoOK("show", "temp-files", "--json"); !strings.Contains(got, `"replaced":{"by":["memory-only"],"current":["memory-only"]}`) {
		t.Errorf("JSON: %s", got)
	}
	p.pmoInOK(`
add design "Stream the file" --id stream
link stream replaces temp-files
`, "batch")
	if got := p.pmoOK("show", "temp-files"); !strings.Contains(got, "replaced: by memory-only and stream, which all stand until one replaces the others\n") {
		t.Errorf("two that replace one:\n%s", got)
	}
	r := p.pmo("check")
	if want := "pmo: reminder: replaced in a chain that loops or that ends in two items that both stand, so which guidance is current is unclear (3): temp-files (memory-only, stream), loop-a (loop-b), loop-b (loop-a)"; !strings.Contains(r.err, want) {
		t.Errorf("check: %+v", r)
	}
}

// On the page a link to a replaced decision is quiet, as what is done, and its title says what replaced it and the
// guidance current now, as the CLI says it.
func TestThePageQuietsALinkToAReplacedDecision(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := replacedProject(t)
	p.pmoInOK(`
link export relates naming-1
add decision "Way out" --id loop-out
link loop-out replaces loop-a
link export relates loop-b
`, "batch")
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "panel=roadmap&id=export")
	if !regexp.MustCompile(`<a class="tie is-done"[^>]*title="replaced by Keep data in memory"[^>]*data-peek="keep-files"|<a class="tie is-done"[^>]*data-peek="keep-files"[^>]*title="replaced by Keep data in memory"`).MatchString(dom) {
		i := strings.Index(dom, `data-peek="keep-files"`)
		t.Errorf("the link to the replaced decision is not quiet with its successor named: %s", dom[max(0, i-300):max(0, i)+100])
	}
	if !strings.Contains(dom, `title="replaced by Newer naming, now Newest naming"`) {
		i := strings.Index(dom, `data-peek="naming-1"`)
		t.Errorf("the link to a replaced rule does not name the current one: %s", dom[max(0, i-300):max(0, i)+100])
	}
	if !strings.Contains(dom, `title="replaced by Loop one, now Way out, and a chain of it loops"`) {
		i := strings.Index(dom, `data-peek="loop-b"`)
		t.Errorf("the link to a decision in a loop with a way out does not say both: %s", dom[max(0, i-300):max(0, i)+100])
	}
}

// show marks a replaced item among the children and the referrers as among the links, in text as in JSON, and a few
// plain rules with one replaced are still best read in full.
func TestAReplacedChildOrReferrerIsMarked(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add module Core --id core --path core
add design "Core old" --id core-old --in core
add design "Core new" --id core-new --in core
link core-new replaces core-old
add feature Export --id export
add decision "Keep files on disk" --id keep-files
add decision "Keep data in memory" --id keep-memory
link keep-memory replaces keep-files
`, "batch")
	p.pmoInOK("Holds for [[export]].", "set", "keep-files", "--body", "-")
	if got := p.pmoOK("show", "core"); !strings.Contains(got, "  core-old  1  -  Core old  replaced by core-new\n") {
		t.Errorf("a replaced child:\n%s", got)
	}
	if got := p.pmoOK("show", "export"); !strings.Contains(got, "referred by:\n  keep-files  1  Keep files on disk  replaced by keep-memory\n") {
		t.Errorf("a replaced referrer:\n%s", got)
	}
	if got := p.pmoOK("--no-ids", "show", "core"); !strings.Contains(got, "  -  Core old  replaced by Core new\n") {
		t.Errorf("a replaced child without IDs:\n%s", got)
	}
	plain := newProject(t)
	plain.pmoInOK(`
add design "Rule one" --id r1
add design "Rule two" --id r2
link r2 replaces r1
`, "batch")
	if got := plain.pmoOK("summary"); !strings.Contains(got, "  design: 1 to follow (1 replaced, left out), best read in full before any work: pmo tree design --full\n") {
		t.Errorf("summary:\n%s", got)
	}
}
