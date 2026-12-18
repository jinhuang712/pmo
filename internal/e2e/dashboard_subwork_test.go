package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Grouped by checkpoint, the dashboard puts an item where the fact owner does: under the checkpoints that
// deliver it, else under those of the item it sits under. A child planned on its own leaves the group of its parent,
// and the child of an item that two checkpoints deliver is in the group of each, so that neither hides the other. An
// item that only blocks a checkpoint, and its child, are unplanned, as the list of the open unplanned says, and stand
// under none.
func TestTheDashboardGroupsWorkUnderEveryCheckpointThatOwnsIt(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "First stop" --id c1
add checkpoint "Second stop" --id c2
add checkpoint "Third stop" --id c3
add feature "Export" --id ff
add task "Quote titles" --id tt --in ff
add task "Own place" --id own --in ff
add task "Blocker" --id bk
add task "Under the blocker" --id ub --in bk
link bk blocks c1
plan ff --in c1
plan own --in c3
link c2 delivers ff
`, "batch")
	p.pmoOK("dashboard")
	groups := checkpointGroups(t, filepath.Join(p.dir, "pmo.html"), "panel=tasks&group=checkpoint")
	for title, want := range map[string][]string{"First stop": {"tt"}, "Second stop": {"tt"}, "Third stop": {"own"}, "No checkpoint": {"bk", "ub"}} {
		for _, id := range []string{"tt", "own", "bk", "ub"} {
			has := strings.Contains(groups[title], `data-id="`+id+`"`)
			if has != slices.Contains(want, id) {
				t.Errorf("group %s: %s is there: %v, want %v:\n%s", title, id, has, !has, groups[title])
			}
		}
	}
	if got := p.pmoOK(append(unplannedList, "--titles")...); !strings.Contains(got, "bk  Blocker") || !strings.Contains(got, "ub  Under the blocker") {
		t.Errorf("the open unplanned do not name what the page puts under no checkpoint:\n%s", got)
	}
}

var (
	tags             = regexp.MustCompile(`<[^>]*>`)
	checkpointMarkRe = regexp.MustCompile(`<span class="twig-node[^"]*"[^>]*>[0-9]+</span>`)
)

func TestCheckpointBoardNamesParentOfOpenSubwork(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "First stop" --id first
add feature "Export" --id export --status verified --proof checked
add task "Quote titles" --id quote --in export --status building
add task "Check links" --id links --in export --status verified --proof checked
add task "Own place" --id own --in export
plan export own --in first
`, "batch")
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "panel=tasks&view=board&group=checkpoint")
	body, _, _ := strings.Cut(dom, `<script id="pmo-data"`)
	if !strings.Contains(body, "First stop") {
		t.Fatal("a single checkpoint must remain visible for inherited work")
	}
	for id, title := range map[string]string{"quote": "Export Quote titles", "links": "Check links", "own": "Own place"} {
		_, row, _ := strings.Cut(body, `data-id="`+id+`"`)
		row, _, _ = strings.Cut(row, "</a>")
		_, row, _ = strings.Cut(row, `<span class="tile-title">`)
		if got := strings.Join(strings.Fields(tags.ReplaceAllString(row, " ")), " "); got != title {
			t.Errorf("%s: got %q, want %q", id, got, title)
		}
	}
}

// checkpointGroups reads the groups of a panel grouped by checkpoint: the rows of each, by the title of its checkpoint,
// or by "No checkpoint".
func checkpointGroups(t *testing.T, page, hash string) map[string]string {
	t.Helper()
	body, _, _ := strings.Cut(dumpDOM(t, page, hash), `<script id="pmo-data"`)
	groups := map[string]string{}
	for _, part := range strings.Split(body, `<h2 class="head place">`)[1:] {
		head, rows, _ := strings.Cut(part, "</h2>") // a checkpoint's head is the square with its number and its title, and the last is "No checkpoint"
		groups[tags.ReplaceAllString(checkpointMarkRe.ReplaceAllString(head, ""), "")] = rows
	}
	return groups
}

// The road of the dashboard counts the work of a checkpoint as the CLI does: a decision that it delivers is a
// reference and no work, an eval that it delivers is done when its result passes, and a blocker holds it back only
// while pmo knows when the blocker is done and it is not, so a decision blocks nothing and an unmet eval does.
func TestTheDashboardCountsWorkAsTheCLIDoes(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "First stop" --id c1 --status agreed
add feature "Export" --id ff --status verified --proof a-test
add task "Quote titles" --id tt
add decision "Choose a format" --id dec
add eval "Speed" --id ev --target fast --value fast --result met
add eval "Size" --id sz --target small
link c1 delivers ff
link c1 delivers tt
link c1 delivers dec
link c1 delivers ev
link dec blocks c1
link sz blocks c1
add checkpoint "Second stop" --id c2 --status agreed
link dec blocks c2
`, "batch")
	if got := p.pmoOK("summary"); !strings.Contains(got, "2 of 3 delivered items verified") {
		t.Fatalf("the CLI counts otherwise than the test expects:\n%s", got)
	}
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "panel=road&id=c1")
	body, _, _ := strings.Cut(dom, `<script id="pmo-data"`)
	if !strings.Contains(body, `title="2 of 3 verified"`) {
		t.Errorf("the road does not count 2 of 3 verified, as the CLI does:\n%s", gateCounts(body))
	}
	blockers := blockersOf(body)
	if !strings.HasPrefix(blockers, "<span>1 blocker</span>") || !strings.Contains(blockers, `data-id="sz"`) || strings.Contains(blockers, `data-id="dec"`) {
		t.Errorf("the blockers of the checkpoint are not the unmet eval alone:\n%s", blockers)
	}
	// the decision is no work, yet it stands in a box under the checkpoint, as delivers one step names it
	if !regexp.MustCompile(`<span>1 decision</span></h2><a class="row"[^>]*data-id="dec"`).MatchString(body) {
		t.Error("the road does not list the decision that the first stop delivers")
	}
	// the inspector marks blocked-by as a halt where a blocker holds: the unmet eval does, the decision alone does not
	halted := regexp.MustCompile(`<dt class="ties-name st-halted">blocked by`)
	if !halted.MatchString(body) {
		t.Error("the inspector does not mark the unmet eval that blocks the first stop")
	}
	second, _, _ := strings.Cut(dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "panel=road&id=c2"), `<script id="pmo-data"`)
	if !strings.Contains(second, `<dt class="ties-name">blocked by`) || halted.MatchString(second) {
		t.Error("the inspector marks a decision that blocks the second stop as a halt, or names no blocked by")
	}
}

// gateCounts gives the counts of the checkpoints on the road, for a failure to show.
func gateCounts(body string) string {
	return strings.Join(regexp.MustCompile(`class="gate-count"[^>]*`).FindAllString(body, -1), "\n")
}

// blockersOf gives the block of the blockers of the checkpoint on the road: its head says how many, and its rows follow.
func blockersOf(body string) string {
	at := regexp.MustCompile(`<span>\d+ blockers?</span></h2>`).FindStringIndex(body)
	if at == nil {
		return ""
	}
	block, _, _ := strings.Cut(body[at[0]:], `</div>`)
	return block
}

// A group of features is no work on its own: the fact schedulable is false for it, so on the page it stands only
// under the checkpoints that deliver it, and a group under planned work does not take the checkpoint of that work.
func TestTheDashboardPutsAGroupOfFeaturesUnderItsOwnCheckpointsAlone(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "First" --id c1
add checkpoint "Second" --id c2
add feature "Loose group" --id lg --status agreed
add feature "Planned part" --id lp --in lg --status agreed
add feature "Planned top" --id pt --status agreed
add feature "Group under it" --id gu --in pt --status agreed
add feature "Part planned first" --id gp --in gu --status agreed
plan lp gp --in c1
plan pt --in c2
`, "batch")
	p.pmoInOK(`
add screen "Export screen" --id sc --class screen
add screen "Export menu" --id scm --class menu --in sc
plan sc --in c1
`, "batch")
	p.pmoOK("dashboard")
	// a part of a delivered screen is no work of its own, as the fact schedulable says, and stands under no checkpoint
	if cps := pageCheckpoints(t, filepath.Join(p.dir, "pmo.html")); !slices.Equal(cps["sc"], []string{"c1"}) || len(cps["scm"]) > 0 {
		t.Errorf("the page puts the screen under %v and its part under %v", cps["sc"], cps["scm"])
	}
	groups := checkpointGroups(t, filepath.Join(p.dir, "pmo.html"), "panel=features&group=checkpoint")
	for title, want := range map[string][]string{"First": {"lp", "gp"}, "Second": {"pt"}, "No checkpoint": {"lg", "gu"}} {
		for _, id := range []string{"lp", "gp", "pt", "lg", "gu"} {
			if has := strings.Contains(groups[title], `data-id="`+id+`"`); has != slices.Contains(want, id) {
				t.Errorf("group %s: %s is there: %v, want %v", title, id, has, !has)
			}
		}
	}
}

// An issue that blocks a checkpoint says so in its row, unless the list, grouped by checkpoint, stands it under that
// checkpoint: a blocker outside the plan stands under none and still says what it blocks.
func TestAnIssueSaysWhatItBlocksUnlessItStandsUnderIt(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "First" --id c1
add checkpoint "Second" --id c2
add issue "Planned blocker" --id pb --class todo
add issue "Blocker outside the plan" --id bo --class todo
plan pb --in c1
link pb blocks c1
link pb blocks c2
link bo blocks c1
`, "batch")
	p.pmoOK("dashboard")
	groups := checkpointGroups(t, filepath.Join(p.dir, "pmo.html"), "panel=issues&group=checkpoint")
	said := func(group, id string) string {
		_, row, _ := strings.Cut(groups[group], `data-id="`+id+`"`)
		row, _, _ = strings.Cut(row, "</a>")
		return tags.ReplaceAllString(row, " ")
	}
	if got := said("No checkpoint", "bo"); !strings.Contains(got, "First") {
		t.Errorf("the blocker outside the plan does not say what it blocks: %s", got)
	}
	if got := said("First", "pb"); !strings.Contains(got, "Second") || strings.Contains(got, "First") {
		t.Errorf("the planned blocker should name the second checkpoint alone: %s", got)
	}
}

// pageCheckpoints reads, from the data of the page, the checkpoints that each item stands under.
func pageCheckpoints(t *testing.T, page string) map[string][]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(page))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)<script id="pmo-data" type="application/json">(.*?)</script>`).FindSubmatch(raw)
	if m == nil {
		t.Fatal("the page has no data")
	}
	var data struct {
		Items []struct {
			ID          string   `json:"id"`
			Checkpoints []string `json:"checkpoints"`
		} `json:"items"`
	}
	if err := json.Unmarshal(m[1], &data); err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, it := range data.Items {
		out[it.ID] = it.Checkpoints
	}
	return out
}
