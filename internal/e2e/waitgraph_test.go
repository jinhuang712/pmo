package e2e

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// shipsOnlyProject is a release that ships Review and Publish and waits for nothing, Publish waiting for Prepare.
func shipsOnlyProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint Prepare --id prepare --status agreed
add checkpoint Review --id review --status agreed
add checkpoint Publish --id publish --status agreed
link publish waits-for prepare
add release v1 --id v1
link v1 ships review
link v1 ships publish
`, "batch")
	return p
}

func count(dom, pattern string) int { return len(regexp.MustCompile(pattern).FindAllString(dom, -1)) }

// The pane of a release that only ships its checkpoints draws what it waits for through them: a node for each open
// stop, what waits for nothing open on a green ground, a line for each wait that no other path gives, and the tree
// below, which grows from those toward the release and leaves it out. A stop that waits for nothing open draws no
// graph, and a loop is said in words in place of an order, over the walk back from the stop.
func TestPagePrereqGraph(t *testing.T) {
	t.Parallel()
	p := shipsOnlyProject(t)
	p.pmoOK("dashboard")
	page := filepath.Join(p.dir, "pmo.html")
	dom := dumpDOM(t, page, "id=v1")
	if n := count(dom, `class="wg-node[^"]*"`); n != 4 {
		t.Errorf("%d nodes in the graph of the release, want v1, Review, Publish and Prepare", n)
	}
	if n := count(dom, `class="wg-line"`); n != 3 {
		t.Errorf("%d lines, want the 3 waits", n)
	}
	if n := count(dom, `class="wg-row`); n != 3 {
		t.Errorf("%d rows in the tree, want Prepare, Publish and Review", n)
	}
	if !strings.Contains(dom, `class="wg-node is-target" href="#id=v1"`) || count(dom, `class="wg-node is-ready"`) != 2 || count(dom, `class="wg-row is-ready"`) != 2 {
		t.Errorf("the target or the stops that can be acted on now are not marked")
	}
	if dom := dumpDOM(t, page, "id=prepare"); strings.Contains(dom, `class="wait-graph"`) {
		t.Errorf("a stop that waits for nothing open draws a graph")
	}
	p.pmoOK("link", "prepare", "waits-for", "publish")
	p.pmoOK("dashboard")
	dom = dumpDOM(t, page, "id=v1")
	if !strings.Contains(dom, `class="wg-loop"`) || strings.Contains(dom, `class="wg-graph"`) || !strings.Contains(dom, "↺") {
		t.Errorf("a loop is not said in place of an order")
	}
}
