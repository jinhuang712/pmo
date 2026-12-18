package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

func setupScopedRulesProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.write("global.md", "Always check inputs.")
	p.write("cli.md", "Keep stdout clean.")
	p.write("views.md", "Keep one-file assets inline.")
	p.pmoInOK(`
add module "CLI" --id cli --path internal/cli
add design "Global coding rule" --id global-rule --tag coding --summary "applies everywhere" --body @global.md
add design "CLI rule" --id cli-rule --tag cli --in cli --summary "stdout hygiene" --body @cli.md
add design "Views rule" --id views-rule --tag dashboard --scope internal/views --summary "dashboard HTML rule" --body @views.md
add design "Docs formatting rule" --id docs-rule --tag docs --scope CLI.md --summary "markdown rule"
add decision "CLI boundary" --id cli-decision --tag architecture --scope internal/cli --summary "engine owns logic"
`, "batch")
	return p
}

func TestScopedRulesAndGranularity(t *testing.T) {
	t.Parallel()
	p := setupScopedRulesProject(t)
	queries := p.inProcess()
	checkScopedFiltering(t, queries)
	checkGranularityModes(t, queries)
	checkSummaryGuidance(t, p)
	checkScopeSetAndShow(t, p)
}

func checkScopedFiltering(t *testing.T, p *project) {
	t.Helper()
	cliRules := p.pmoOK("tree", "design", "--for", "internal/cli/read.go")
	wantAll(t, cliRules, "global-rule", "cli-rule")
	for _, excluded := range []string{"views-rule", "docs-rule"} {
		if strings.Contains(cliRules, excluded) {
			t.Errorf("tree --for internal/cli/read.go leaked %q:\n%s", excluded, cliRules)
		}
	}
	viewsRules := p.pmoOK("tree", "design", "--for", "./internal/views/summary.go")
	wantAll(t, viewsRules, "global-rule", "views-rule")
	if strings.Contains(viewsRules, "cli-rule") {
		t.Errorf("tree --for internal/views leaked cli-rule:\n%s", viewsRules)
	}
	tagged := p.pmoOK("tree", "design", "--tag", "coding,docs")
	wantAll(t, tagged, "global-rule", "docs-rule")
	if strings.Contains(tagged, "views-rule") {
		t.Errorf("tree --tag leaked views-rule:\n%s", tagged)
	}
	decisions := p.pmoOK("list", "--kind", "decision", "--for", "internal/cli")
	wantAll(t, decisions, "cli-decision")
}

func checkGranularityModes(t *testing.T, p *project) {
	t.Helper()
	if got := strings.TrimSpace(p.pmoOK("tree", "design", "--count")); got != "4" {
		t.Errorf("tree design --count = %q, want 4", got)
	}
	var cnt struct{ Count int }
	if err := json.Unmarshal([]byte(p.pmoOK("list", "--kind", "design", "--for", "internal/cli", "--count", "--json")), &cnt); err != nil || cnt.Count != 2 {
		t.Fatalf("list --count --json = %+v, err=%v", cnt, err)
	}
	titles := p.pmoOK("tree", "design", "--titles")
	wantAll(t, titles, "Global coding rule  [global-rule]", "Views rule  [views-rule]")
	if strings.Contains(titles, "dashboard HTML rule") || strings.Contains(titles, "Keep one-file assets inline.") {
		t.Errorf("tree --titles leaked summary or body:\n%s", titles)
	}
	listTitles := p.pmoOK("list", "--kind", "design", "--titles")
	wantLines(t, listTitles, "global-rule  Global coding rule")
	listSum := p.pmoOK("list", "--kind", "design", "--for", "internal/views", "--summary")
	wantAll(t, listSum, "global-rule", "applies everywhere", "views-rule", "dashboard HTML rule")
	if strings.Contains(listSum, "Keep one-file assets inline.") {
		t.Errorf("list --summary leaked body:\n%s", listSum)
	}
	listFull := p.pmoOK("list", "--kind", "design", "--tag", "dashboard", "--full")
	wantAll(t, listFull, "views-rule", "dashboard HTML rule", "Keep one-file assets inline.")
	for _, bad := range [][]string{{"tree", "--titles", "--full"}, {"list", "--count", "--summary"}, {"tree", "--for", "/abs"}} {
		if r := p.pmo(bad...); r.code != 2 {
			t.Errorf("%v should exit 2, got %d (%q)", bad, r.code, r.err)
		}
	}
}

func checkSummaryGuidance(t *testing.T, p *project) {
	t.Helper()
	sum := p.pmoOK("summary")
	wantAll(t, sum, "design:", "tags:", "2 scoped", "use --titles, --tag, or --for <path>")
}

func checkScopeSetAndShow(t *testing.T, p *project) {
	t.Helper()
	if got := p.pmoOK("show", "views-rule"); !strings.Contains(got, "scopes:   internal/views") {
		t.Errorf("show views-rule lacks scopes:\n%s", got)
	}
	p.pmoOK("set", "docs-rule", "scope=README.md,README_CN.md")
	after := p.pmoOK("tree", "design", "--for", "README_CN.md")
	wantAll(t, after, "docs-rule", "global-rule")
	p.pmoOK("set", "docs-rule", "scope=")
	if got := p.pmoOK("tree", "design", "--for", "internal/views"); !strings.Contains(got, "docs-rule") {
		t.Errorf("cleared scope did not become global:\n%s", got)
	}
}
