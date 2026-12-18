package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

// twoRoads is a store of version 2 where a checkpoint at the root and one in a module both deliver the same three
// features. Plan would move them, so the second checkpoint gets them by links made by hand, each with its place.
func twoRoads(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoOK("upgrade")
	p.pmoInOK(`
add module "App" --id app --path app
add checkpoint "Root road" --id root-road --status building
add checkpoint "App road" --id app-road --in app --status building
add feature "Ant" --id ant --status agreed
add feature "Bee" --id bee --status agreed
add feature "Cat" --id cat --status agreed
plan ant bee cat --in root-road --first
link app-road delivers cat step=h
link app-road delivers bee step=p
link app-road delivers ant step=t
`, "batch")
	return p
}

func TestTwoCheckpointsGiveOneItemAPlaceEach(t *testing.T) {
	t.Parallel()
	p := twoRoads(t)
	p.wantWork("root-road", "ant bee cat")
	p.wantWork("app-road", "cat bee ant")
	got := p.storeText()
	if !strings.HasPrefix(got, "pmo 2\n") || strings.Contains(got, "\nstep: ") {
		t.Fatalf("not a store of version 2 with the steps on the links:\n%s", got)
	}
	for _, want := range []string{"link: delivers ant step=", "link: delivers cat step="} {
		if strings.Count(got, want) != 2 {
			t.Errorf("each checkpoint has a %q:\n%s", want, got)
		}
	}
	// placing an item in one road leaves the other road as it was
	p.pmoOK("link", "app-road", "delivers", "ant", "step=d")
	p.wantWork("app-road", "ant cat bee")
	p.wantWork("root-road", "ant bee cat")
	// taking an item out of one road takes its place there only
	p.pmoOK("unlink", "app-road", "delivers", "cat")
	p.wantWork("app-road", "ant bee")
	p.wantWork("root-road", "ant bee cat")
	// plan gives an item one checkpoint, and takes it out of the other road
	p.pmoOK("plan", "bee", "--in", "root-road", "--first")
	p.wantWork("root-road", "bee ant cat")
	p.wantWork("app-road", "ant")
}

func TestTheNextItemOfEachRoadIsItsOwn(t *testing.T) {
	t.Parallel()
	p := twoRoads(t)
	got := p.pmoOK("summary")
	wantAll(t, got, "planned: ant → bee → cat", "planned: cat → bee → ant")
	if strings.Count(got, "no next: 3 assignment conflicts") != 2 || strings.Contains(got, "  next: ") {
		t.Fatalf("both roads must report the conflict and withhold recommendations:\n%s", got)
	}
	if got := p.pmoOK("tree", "checkpoint"); !strings.Contains(got, "Root road  0 of 3 verified") || !strings.Contains(got, "App road  0 of 3 verified") {
		t.Errorf("tree checkpoint:\n%s", got)
	}

	// Bee stays on both roads. Each road can now recommend its own first item.
	p.pmoInOK("unlink app-road delivers ant\nunlink root-road delivers cat\n", "batch")
	root, app, _ := strings.Cut(p.pmoOK("summary"), "\nApp [app]\n")
	wantAll(t, root, "  next: ant  ", "planned: ant → bee")
	wantAll(t, app, "  next: cat  ", "planned: cat → bee")
}

func TestTheDashboardHoldsTheWorkOfEachRoadInItsOrder(t *testing.T) {
	t.Parallel()
	p := twoRoads(t)
	p.pmoOK("dashboard")
	data, _ := splitPage(t, p.read("pmo.html"))
	var d struct {
		Items []struct {
			ID    string
			Links []struct{ Type, Target string }
		}
	}
	if err := json.Unmarshal([]byte(data), &d); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"root-road": "ant bee cat", "app-road": "cat bee ant"}
	for _, it := range d.Items {
		w, ok := want[it.ID]
		if !ok {
			continue
		}
		var work []string
		for _, l := range it.Links {
			if l.Type == "delivers" {
				work = append(work, l.Target)
			}
		}
		if got := strings.Join(work, " "); got != w {
			t.Errorf("the dashboard has the work of %s as %q, want %q", it.ID, got, w)
		}
	}
}
