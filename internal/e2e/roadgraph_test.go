package e2e

import (
	_ "embed"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

//go:embed testdata/roadgraph.test.js
var roadGraphChecks string

// dice gives the same throws on every run, so that a road that fails can be looked at again.
type dice uint32

// throw is one of the n numbers from 0.
func (d *dice) throw(n int) int {
	*d ^= *d << 13
	*d ^= *d >> 17
	*d ^= *d << 5
	return int(*d>>1) % n
}

// randomRoads is a project of n modules, each with a road of its own: stretches of checkpoints between milestones, each
// checkpoint waiting for some of those before it, in its stretch or across a milestone, and some of them held.
func randomRoads(n int) string {
	r := dice(1)
	var b strings.Builder
	for m := range n {
		fmt.Fprintf(&b, "add module \"Part %d\" --id part-%d --path part-%d\n", m, m, m)
		var road []string
		for s := range 1 + r.throw(3) {
			start := len(road)
			for range 1 + r.throw(7) {
				id := fmt.Sprintf("p%d-c%d", m, len(road))
				status := "agreed"
				if r.throw(9) == 0 {
					status = "on-hold"
				}
				fmt.Fprintf(&b, "add checkpoint \"Stop %s\" --id %s --in part-%d --status %s\n", id, id, m, status)
				for i, to := range road {
					if i >= start && r.throw(3) == 0 || i < start && r.throw(12) == 0 {
						fmt.Fprintf(&b, "link %s waits-for %s\n", id, to)
					}
				}
				road = append(road, id)
			}
			fmt.Fprintf(&b, "add milestone \"Gate %d\" --id p%d-m%d --in part-%d\n", s, m, s, m)
		}
	}
	return b.String()
}

// The drawing on top of a road says what the plan says, whatever its shape: the lines lead to a stop from what it waits
// for and from nothing else, what waits for equally much stands in one column, every milestone stands on one level, the
// pale ground lies under what can start and nothing else, and no line runs through a stop.
func TestTheDrawingOfARoadSaysWhatThePlanSays(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(randomRoads(60), "batch")
	p.pmoOK("dashboard")
	p.write("check-graph.html", strings.Replace(p.read("pmo.html"), "</body>", "<script>"+roadGraphChecks+"</script></body>", 1))
	dom := dumpDOMWhen(t, filepath.Join(p.dir, "check-graph.html"), "", `!!document.getElementById("graph-result")`)
	if got := regexp.MustCompile(`<output id="graph-result">([^<]*)`).FindStringSubmatch(dom); len(got) < 2 || got[1] != "passed 60" {
		t.Errorf("the drawing and the plan differ: %v", strings.ReplaceAll(fmt.Sprint(got), " | ", "\n"))
	}
}

// openRoad is a road with the stops of the drawing that the words below name: two that can start, one of them opened, one on
// hold, two that wait for each other, and a milestone with one checkpoint after it.
const openRoad = `
add checkpoint "Reached" --id reached --status verified --proof run
add checkpoint "Open this" --id first --status agreed
add checkpoint "Open that" --id second --status building
add checkpoint "Stands still" --id still --status on-hold
add checkpoint "Round" --id round --status agreed
add checkpoint "And round" --id and-round --status agreed
add checkpoint "Only an idea" --id thought
add milestone "Shown" --id shown
add checkpoint "Afterwards" --id after --status agreed
link round waits-for and-round
link and-round waits-for round
add task "A part" --id a-part --status verified --proof run
plan a-part --in second
`

// A stop of the drawing says in words what its look says: its name, how far it is, and whether it can start. Its name is no
// text of the drawing, and shows with the card of the stop. What is reached is not drawn.
func TestEachStopOfTheDrawingSaysWhatItIs(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(openRoad, "batch")
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "id=first")
	_, graph, _ := strings.Cut(dom, `<svg class="graph"`)
	graph, _, _ = strings.Cut(graph, "</svg>")
	for _, want := range []string{
		`href="#id=first" data-peek="first" aria-label="Open this, 0 of 0 verified, Can start"`,
		`aria-label="Open that, 1 of 1 verified, In progress"`,
		`aria-label="Stands still, 0 of 0 verified, on hold"`,
		`aria-label="Round, 0 of 0 verified, Waiting"`,
		`aria-label="Shown, not cleared yet"`,
		`aria-label="Afterwards, 0 of 0 verified, Waiting"`,
	} {
		if !strings.Contains(graph, want) {
			t.Errorf("the drawing lacks %s:\n%s", want, graph)
		}
	}
	for what, want := range map[string]int{`class="graph-stop`: 8, `graph-frame is-open`: 1, `graph-bars`: 1, `is-loop`: 2} {
		if got := strings.Count(graph, what); got != want {
			t.Errorf("%d of %s, want %d", got, what, want)
		}
	}
	if strings.Contains(graph, "Reached") || strings.Contains(graph, ">Open this<") {
		t.Errorf("the drawing holds a reached stop, or a name:\n%s", graph)
	}
	if !strings.Contains(dom, `class="graph-say">Some of these wait for each other in a loop`) {
		t.Error("a loop on the road is not said")
	}
}

// Many stops that can go side by side stand close together, so that the list under the drawing stays in sight, and the road
// leads into them and out of them once.
func TestManyStopsSideBySideStandCloseTogether(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	var b strings.Builder
	for i := range 20 {
		fmt.Fprintf(&b, "add checkpoint \"Stop %d\" --id stop-%d --status agreed\n", i, i)
	}
	b.WriteString("add milestone \"Shown\" --id shown\n")
	p.pmoInOK(b.String(), "batch")
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "")
	size := regexp.MustCompile(`<svg class="graph" width="([\d.]+)" height="([\d.]+)"`).FindStringSubmatch(dom)
	if size == nil || strings.Count(dom, `class="graph-line"`) != 1 || strings.Count(dom, `class="graph-pack graph-ready"`) != 1 {
		t.Fatalf("twenty stops side by side are no pack with one line out of it: %v", size)
	}
	if high, _ := strconv.ParseFloat(size[2], 64); high > 160 {
		t.Errorf("the drawing is %v px high", high)
	}
}

// The page of a project that holds nothing yet opens, and says so.
func TestThePageOfAnEmptyProjectOpens(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoOK("dashboard")
	if dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), ""); !strings.Contains(dom, "<p>This project has no checkpoint yet.</p>") {
		t.Errorf("the page of an empty project does not open:\n%.2000s", dom)
	}
}
