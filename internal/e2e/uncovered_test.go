package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// coverageProject has one must-have feature and one design rule for every kind of evidence, and one real test file.
func coverageProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	if err := os.Mkdir(filepath.Join(p.dir, "docs"), 0o750); err != nil {
		t.Fatal(err)
	}
	p.write("docs/run.md", "the run\n")
	p.deleteCommitted("docs/gone.md")
	p.write("real_test.go", "package x\n\nfunc TestReal(t *testing.T) {}\n")
	p.pmoInOK(`
add objective "Quality" --id obj
add eval "Latency" --id ev --in obj
add taskset "Scoped suite" --id suite --on feature --scope internal/scoped
add feature "Bare" --id bare --class must-have
add feature "Checked" --id checked --class must-have
add feature "Passing" --id passing --class must-have
add feature "Watching" --id watching --class must-have
add feature "Standing" --id standing --class must-have --scope internal/scoped
add feature "Real proof" --id real-proof --class must-have
add feature "Missing proof" --id missing-proof --class must-have
add feature "Prose proof" --id prose-proof --class must-have
add feature "File proof" --id file-proof --class must-have
add feature "Missing file" --id missing-file --class must-have
add feature "Nice" --id nice --class good-to-have
add feature "Gone" --id gone --class must-have
add design "Checked rule" --id checked-rule
add design "Bare rule" --id bare-rule
link ev checks checked
link passing must-pass ev
link watching watches suite
link ev checks checked-rule
set real-proof proof=TestReal
set missing-proof proof=TestNowhere
set file-proof proof="docs/run.md"
set missing-file proof="docs/gone.md"
set prose-proof proof="ran it by hand"
set gone status=not-planned
`, "batch")
	return p
}

// uncoveredList is the read that replaces list --uncovered: the must-have features, not put away, with no evidence.
var uncoveredList = []string{"list", "feature", "--class", "must-have", "--away", "false", "--evidence", ":none"}

// uncoveredWith is uncoveredList with more arguments.
func uncoveredWith(args ...string) []string { return append(slices.Clone(uncoveredList), args...) }

func (p *project) uncovered(args ...string) []string {
	p.t.Helper()
	var ids []string
	for line := range strings.SplitSeq(strings.TrimSpace(p.pmoOK(uncoveredWith(append([]string{"--titles"}, args...)...)...)), "\n") {
		if f := strings.Fields(line); len(f) > 0 {
			ids = append(ids, f[0])
		}
	}
	return ids
}

func TestListUncoveredKeepsOnlyItemsWithoutEvidence(t *testing.T) {
	t.Parallel()
	p := coverageProject(t)
	got := strings.Join(p.uncovered(), " ")
	for _, id := range []string{"bare", "missing-proof", "missing-file", "prose-proof"} {
		if !strings.Contains(" "+got+" ", " "+id+" ") {
			t.Errorf("%s should be uncovered, got: %s", id, got)
		}
	}
	for _, id := range []string{"checked", "passing", "watching", "standing", "real-proof", "file-proof", "checked-rule", "bare-rule", "nice", "gone", "ev", "suite"} {
		if strings.Contains(" "+got+" ", " "+id+" ") {
			t.Errorf("%s should not be listed, got: %s", id, got)
		}
	}
}

func TestListUncoveredStandingTasksetCoversByKindAndScope(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add taskset "Views suite" --id views-suite --on feature --scope internal/views
add feature "In views" --id in-views --class must-have --scope internal/views
add feature "Elsewhere" --id elsewhere --class must-have --scope internal/cli
`, "batch")
	if got := strings.Join(p.uncovered(), " "); got != "elsewhere" {
		t.Fatalf("only the feature outside the scope should be uncovered, got %q", got)
	}
}

func TestListUncoveredEvidenceIsPerItem(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add objective "Quality" --id obj
add eval "Latency" --id ev --in obj
add feature "Parent" --id parent --class must-have
add feature "Child" --id child --class must-have --in parent
add feature "Other parent" --id other --class must-have
add feature "Other child" --id other-child --class must-have --in other
link ev checks parent
link other-child must-pass ev
`, "batch")
	if got := strings.Join(p.uncovered(), " "); got != "child other" {
		t.Fatalf("parent evidence must not cover its child, nor the reverse: got %q", got)
	}
}

func TestListUncoveredComposesWithOtherFlags(t *testing.T) {
	t.Parallel()
	p := coverageProject(t)
	if got := strings.TrimSpace(p.pmoOK(uncoveredWith("--count")...)); got != "4" {
		t.Fatalf("--count: want 4, got %q", got)
	}
	if got := strings.TrimSpace(p.pmoOK("list", "design", "--class", "must-have", "--away", "false", "--evidence", ":none", "--count")); got != "0" {
		t.Fatalf("--kind design --count: want 0, got %q", got)
	}
	if got := strings.Join(p.uncovered("--limit", "1"), " "); got != "bare" {
		t.Fatalf("--kind feature --limit 1: got %q", got)
	}
	var count map[string]int
	if err := json.Unmarshal([]byte(p.pmoOK(uncoveredWith("--count", "--json")...)), &count); err != nil || count["count"] != 4 {
		t.Fatalf("--json --count: %v %v", count, err)
	}
	var rows []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(p.pmoOK(uncoveredWith("--json", "--select", "id")...)), &rows); err != nil || len(rows) != 4 {
		t.Fatalf("--json --select: %v %v", rows, err)
	}
	if got := strings.TrimSpace(p.pmoOK(uncoveredWith("--tag", "nonesuch", "--count")...)); got != "0" {
		t.Fatalf("--tag with no match: got %q", got)
	}
}

// TestListUncoveredIsGone pins the usage error of --uncovered, which names the list of general flags that replaces it.
func TestListUncoveredIsGone(t *testing.T) {
	t.Parallel()
	p := coverageProject(t)
	r := p.pmo("list", "--uncovered", "--count")
	if want := "pmo: list: --uncovered is no longer a flag; the must-have features with no evidence are pmo list feature --class must-have --away false --evidence :none\n"; r.code != 2 || r.err != want {
		t.Errorf("exit %d, stderr %q", r.code, r.err)
	}
}

func TestSummaryUncoveredLine(t *testing.T) {
	t.Parallel()
	p := coverageProject(t)
	if out := p.pmoOK("summary"); !strings.Contains(out, "  uncovered: 4 must-have features (run "+uncoveredCmd+")\n") {
		t.Fatalf("summary lacks the uncovered line:\n%s", out)
	}
	var s struct {
		Scopes []struct {
			Uncovered map[string]int `json:"uncovered"`
		} `json:"scopes"`
	}
	if err := json.Unmarshal([]byte(p.pmoOK("summary", "--json")), &s); err != nil || len(s.Scopes) != 1 || len(s.Scopes[0].Uncovered) != 1 || s.Scopes[0].Uncovered["features"] != 4 {
		t.Fatalf("summary --json: %+v %v", s, err)
	}
	// Cover everything left, and the line goes.
	for _, id := range []string{"bare", "missing-proof", "missing-file", "prose-proof"} {
		p.pmoOK("link", id, "watches", "suite")
	}
	out := p.pmoOK("summary")
	if strings.Contains(out, "uncovered") {
		t.Fatalf("no line when nothing is uncovered:\n%s", out)
	}
	if strings.Contains(p.pmoOK("summary", "--json"), `"uncovered"`) {
		t.Fatalf("summary --json should leave out uncovered when it is empty")
	}
}

// A design rule binds every later change and is never proven once, so it never lacks evidence: a rule that nothing checks is
// not listed, not counted by the summary, and the summary has no number of rules in it.
func TestADesignRuleIsNeverCountedAsLackingEvidence(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add design "A rule nothing checks" --id bare-rule
add design "Another rule" --id other-rule
add feature "A must-have" --id must --class must-have
`, "batch")
	if got := strings.Join(p.uncovered(), " "); got != "must" {
		t.Fatalf("only the feature lacks evidence, got %q", got)
	}
	if got := strings.TrimSpace(p.pmoOK("list", "design", "--class", "must-have", "--away", "false", "--evidence", ":none", "--count")); got != "0" {
		t.Fatalf("--kind design --count: want 0, got %q", got)
	}
	if out := p.pmoOK("summary"); !strings.Contains(out, "  uncovered: 1 must-have feature (run "+uncoveredCmd+")\n") || strings.Contains(out, "design rule") {
		t.Fatalf("the summary counts rules:\n%s", out)
	}
	if out := p.pmoOK("summary", "--json"); !strings.Contains(out, `"uncovered":{"features":1}`) {
		t.Fatalf("summary --json:\n%s", out)
	}
	p.pmoOK("set", "must", "status=not-planned")
	if out := p.pmoOK("summary"); strings.Contains(out, "uncovered") {
		t.Fatalf("rules alone leave a line:\n%s", out)
	}
}

// uncoveredCmd is the list that the uncovered line of the summary names.
const uncoveredCmd = "pmo list feature --class must-have --away false --evidence :none"

// The uncovered line of the summary names the list it counts, with --in on the line of a module, and the number is
// the rows of that list, run as printed: the line of the project counts the whole project, a module's its own.
func TestTheUncoveredLineNamesTheListOfWhatItCounts(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add module Core --id core --path core
add module Edge --id edge --path edge
add feature "Core one" --id core-one --in core --class must-have
add feature "Core two" --id core-two --in core --class must-have
add feature "Edge one" --id edge-one --in edge --class must-have
add feature "Root one" --id root-one --class must-have
add feature "Shelved" --id shelved --in core --class must-have --status not-planned
`, "batch")
	sum := p.pmoOK("summary")
	wantAll(t, sum,
		"  uncovered in the whole project: 4 must-have features (run "+uncoveredCmd+")\n",
		"  uncovered: 2 must-have features (run "+uncoveredCmd+" --in core)\n",
		"  uncovered: 1 must-have feature (run "+uncoveredCmd+" --in edge)\n")
	rows := regexp.MustCompile(`(?m)^  uncovered(?: in the whole project)?: (\d+) must-have features? \(run (.*)\)$`)
	found := rows.FindAllStringSubmatch(sum, -1)
	if len(found) != 3 {
		t.Fatalf("uncovered lines in the summary:\n%s", sum)
	}
	for _, m := range found {
		if got := strconv.Itoa(rowsListed(runLine(t, p, m[2]).out)); got != m[1] {
			t.Errorf("%s: %s rows, and the line counts %s", m[2], got, m[1])
		}
	}
}
