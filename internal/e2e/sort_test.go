package e2e

import "testing"

// A list sorts before --limit cuts it, so the limit keeps the first of the sorted rows.
func TestTheListSortsBeforeTheLimit(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add feature Alpha --id alpha --priority P2
add feature Beta --id beta --priority P0
add feature Gamma --id gamma
add feature Delta --id delta --priority P0
`, "batch")
	r := p.pmo("list", "feature", "--sort", "priority", "--limit", "2", "--titles")
	if r.code != 0 || r.out != "beta  Beta\ndelta  Delta\n" || noHints(r.err) != "pmo: showing 2 of 4\n" {
		t.Errorf("--sort priority --limit 2: exit %d\n%s%s", r.code, r.out, r.err)
	}
}
