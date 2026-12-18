package index

import (
	"slices"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

func TestUIUXFieldProblems(t *testing.T) {
	m := store.New()
	m.Version = store.FormatVersion
	m.AddSetting(store.PrototypeDirSetting, "first")
	m.AddSetting(store.PrototypeDirSetting, "second")
	a := &store.Item{ID: "a", Kind: "screen", Title: "A", Rank: "a", Status: "idea", Files: []string{"a.png"}}
	b := &store.Item{ID: "b", Kind: "screen", Title: "B", Rank: "b", Status: "idea"}
	m.Put(a)
	m.Put(b)
	a.SetFileRole("a.png", "unknown")
	used := store.Link{Type: "used-in", Target: "b"}
	a.AddLink(used)
	a.SetLinkValue(used, store.TriggerKey, "tap")
	a.SetLinkValue(used, store.StepKey, "a")
	a.SetLinkValue(used, store.ResultKey, "met")
	leads := store.Link{Type: "leads-to", Target: "b"}
	a.AddLink(leads)
	a.SetLinkValue(leads, store.TriggerKey, "two words")
	x, err := Build(m, preset.V1)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	problems, err := x.Problems()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"only one prototype directory", "role \"unknown\"", "takes no trigger", "takes no step", "takes no result", "trigger must be one word"} {
		if !slices.ContainsFunc(problems, func(p Problem) bool { return strings.Contains(p.Message, want) }) {
			t.Errorf("missing problem %q in %+v", want, problems)
		}
	}
}

// healthy is a small store with no problem, which each case below breaks in its own way.
func healthy() *store.Model {
	m := store.New()
	for _, it := range []*store.Item{
		{ID: "m", Kind: "module", Title: "M", Rank: "a", Path: "docs/m"},
		{ID: "d", Kind: "doc", Title: "D", Parent: "m", Rank: "a", Path: "docs/m/d.md", Body: "See [[f1]]."},
		{ID: "l1", Kind: "lead", Title: "L", Parent: "d", Rank: "a"},
		{ID: "s1", Kind: "section", Title: "S1", Parent: "d", Rank: "b"},
		{ID: "s2", Kind: "section", Title: "S2", Parent: "s1", Rank: "a"},
		{ID: "f1", Kind: "feature", Title: "F1", Parent: "m", Rank: "b", Status: "idea", Class: "magical", Effort: "M", Priority: "P1"},
		{ID: "f2", Kind: "feature", Title: "F2", Parent: "f1", Rank: "a", Status: "building"},
		{ID: "c", Kind: "checkpoint", Title: "C", Parent: "m", Rank: "c", Status: "agreed", Links: []store.Link{{Type: "delivers", Target: "f1"}}},
		{ID: "o", Kind: "objective", Title: "O", Parent: "m", Rank: "d"},
		{ID: "e", Kind: "eval", Title: "E", Parent: "o", Rank: "a", Class: "verdict", Target: "1", Value: "1", Result: "met"},
		{ID: "k", Kind: "decision", Title: "K", Parent: "m", Rank: "e", Was: []string{"old-k"}, Links: []store.Link{{Type: "shapes", Target: "f1"}}},
		{ID: "t", Kind: "task", Title: "T", Rank: "b", Status: "idea"},
	} {
		m.Put(it)
	}
	return m
}

// brokenCases break the healthy store, each in its own way. The lines are what the checker in SQL that came before
// found in each, the same as the checker in Go found in thousands of stores broken at random before SQL was taken
// out. A line marked "*" breaks a rule of the preset.
var brokenCases = []struct {
	name   string
	breaks func(m *store.Model)
	want   []string
}{
	{"none", func(*store.Model) {}, nil},
	{"an item that others point at is removed", func(m *store.Model) { delete(m.Items, "f1") }, []string{
		"  c  missing-link-target  link delivers f1 names no item",
		"  d  missing-ref-target  the body refers to f1, which is no item",
		"  f2  missing-parent  parent f1 names no item; shown at the root",
		"  k  missing-link-target  link shapes f1 names no item",
	}},
	{"a parent names no item", func(m *store.Model) { m.Items["t"].Parent = "ghost"; m.Items["s2"].Parent = "S1" }, []string{
		"* s2  bad-place  section may sit at under doc or page or section, to 5 levels",
		"  s2  missing-parent  parent S1 names no item; shown at the root",
		"  t  missing-parent  parent ghost names no item; shown at the root",
	}},
	{"a loop of one", func(m *store.Model) { m.Items["f2"].Parent = "f2" }, []string{
		"  f2  parent-loop  the item is its own ancestor",
	}},
	{"a loop of two", func(m *store.Model) { m.Items["s1"].Parent = "s2" }, []string{
		"  s1  parent-loop  the item is its own ancestor",
		"  s2  parent-loop  the item is its own ancestor",
	}},
	{"a loop that a tree hangs from", func(m *store.Model) { m.Items["d"].Parent = "s2" }, []string{
		"* d  bad-place  doc may sit at the root or under module",
		"  d  parent-loop  the item is its own ancestor",
		"  s1  parent-loop  the item is its own ancestor",
		"  s2  parent-loop  the item is its own ancestor",
	}},
	{"a parent at a former ID", func(m *store.Model) { m.Items["t"].Parent = "old-k" }, nil},
	{"links to no item and links the preset does not allow", func(m *store.Model) {
		m.Items["t"].Links = []store.Link{{Type: "draws", Target: "f1"}, {Type: "blocks", Target: "ghost"}, {Type: "bogus", Target: "e"}}
		m.Items["k"].Links = append(m.Items["k"].Links, store.Link{Type: "replaces", Target: "t"}, store.Link{Type: "relates", Target: "old-k"})
		m.Items["c"].Links = append(m.Items["c"].Links, store.Link{Type: "delivers", Target: "d"}, store.Link{Type: "must-pass", Target: "e"})
	}, []string{
		"* c  bad-link  link delivers d: delivers links may not end at: module, doc, section",
		"* k  bad-link  link relates k: an item cannot link to itself",
		"* k  bad-link  link replaces t: replaces links may end only at: decision, design",
		"* t  bad-link  link bogus e: link type \"bogus\" is not one of: delivers, ships, blocks, shapes, replaces, draws, must-pass, watches, waits-for, checks, serves, relates, covers, leads-to, used-in",
		"* t  bad-link  link draws f1: draws links may start only at: screen",
		"  t  missing-link-target  link blocks ghost names no item",
	}},
	{"paths that collide", func(m *store.Model) {
		m.Items["f1"].Path = "docs/M/D.md"
		m.Items["t"].Path = "GOALS.md"
		m.Items["o"].Path = "docs/m/ROADMAP.md"
		m.Put(&store.Item{ID: "d2", Kind: "doc", Title: "D2", Parent: "m", Rank: "b", Path: "docs/m/d.md"})
		m.Put(&store.Item{ID: "d3", Kind: "doc", Title: "D3", Parent: "m", Rank: "c", Path: "features.md"})
	}, []string{
		"* d  path-taken  path docs/m/d.md is held by d, d2, f1",
		"* d2  path-taken  path docs/m/d.md is held by d, d2, f1",
		"* d3  path-collides  path features.md is where a doc of the preset is written",
		"* f1  bad-field  kind feature takes no path",
		"* f1  path-taken  path docs/M/D.md is held by d, d2, f1",
		"* o  bad-field  kind objective takes no path",
		"* o  path-collides  path docs/m/ROADMAP.md is where a doc of the preset is written",
		"* t  bad-field  kind task takes no path",
		"* t  path-collides  path GOALS.md is where a doc of the preset is written",
	}},
	{"a former ID that is a current ID", func(m *store.Model) {
		m.Items["k"].Was = append(m.Items["k"].Was, "t")
		m.Items["t"].Was = []string{"t", "old-t"}
	}, []string{
		"  k  former-id-taken  former ID t is also the ID of another item",
		"  t  former-id-taken  former ID t is also the ID of another item",
	}},
	{"values the preset does not know", func(m *store.Model) {
		m.Items["f1"].Kind = "Feature"
		m.Items["f2"].Status = "bogus"
		m.Items["t"].Priority, m.Items["t"].Class, m.Items["t"].Effort = "P9", "todo", "XXL"
		m.Items["e"].Result, m.Items["e"].Class = "bogus", "magical"
	}, []string{
		"* e  unknown-class  class \"magical\" is not one of: verdict, benchmark, comparison, threshold, constraint, measure",
		"* e  unknown-result  result \"bogus\" is not one of: met, missed",
		"* f1  unknown-kind  kind \"Feature\" is not one of: module, doc, page, lead, section, objective, eval, taskset, feature, checkpoint, milestone, release, issue, bug, task, decision, design, screen, story",
		"* f2  bad-place  feature may sit at the root or under feature or module, to 3 levels",
		"* f2  unknown-status  status \"bogus\" is not one of: idea, agreed, specced, building, claimed, on-hold, halted, verified, not-planned, archived",
		"* t  bad-field  kind task takes no class",
		"* t  unknown-effort  effort \"XXL\" is not one of: S, M, L, XL",
		"* t  unknown-priority  priority \"P9\" is not one of: P0, P1, P2, P3",
	}},
	{"the stage an item left", func(m *store.Model) {
		m.Items["f1"].From = "idea"
		m.Items["f2"].Status, m.Items["f2"].From = "on-hold", "claimed"
		m.Items["t"].Status, m.Items["t"].From = "halted", "archived"
		m.Items["c"].Status, m.Items["c"].From = "not-planned", "bogus"
	}, []string{
		"* c  unknown-status  from \"bogus\" is not a stage of the main line",
		"* f1  bad-field  from is kept only while the status is one of: on-hold, halted, not-planned, archived",
		"* t  unknown-status  from \"archived\" is not a stage of the main line",
	}},
	{"fields that are missing or empty", func(m *store.Model) {
		m.Items["f1"].Title, m.Items["s1"].Rank, m.Items["m"].Path, m.Items["e"].Kind = "", "", "", ""
		m.Items["c"].Status, m.Items["d"].Path = "", ""
	}, []string{
		"* c  missing-field  status is required",
		"* d  missing-field  path is required",
		"* e  missing-field  kind is required",
		"* f1  missing-field  title is required",
		"* m  missing-field  path is required",
		"* s1  missing-field  rank is required",
	}},
	{"fields a kind does not take", func(m *store.Model) {
		m.Items["o"].Status, m.Items["f1"].Target, m.Items["f1"].Value = "idea", "x", "y"
		m.Items["k"].Proof, m.Items["k"].Priority, m.Items["k"].Effort, m.Items["k"].Class = "a test", "P0", "S", "magical"
		m.Items["e"].Proof, m.Items["f2"].Result, m.Items["s1"].Path = "a run", "met", "docs/s.md"
	}, []string{
		"* f1  bad-field  kind feature takes no target",
		"* f1  bad-field  kind feature takes no value",
		"* f2  bad-field  kind feature takes no result",
		"* k  bad-field  kind decision takes no class",
		"* k  bad-field  kind decision takes no effort",
		"* k  bad-field  kind decision takes no priority",
		"* k  bad-field  kind decision takes no proof",
		"* o  bad-field  kind objective takes no status",
		"* s1  bad-field  kind section takes no path",
	}},
	{"a second child where one is allowed", func(m *store.Model) {
		m.Put(&store.Item{ID: "l2", Kind: "lead", Title: "L", Parent: "d", Rank: "a"})
		m.Put(&store.Item{ID: "l0", Kind: "lead", Title: "L", Parent: "d", Rank: "0"})
		m.Put(&store.Item{ID: "l3", Kind: "lead", Title: "L", Parent: "ghost", Rank: "b"})
		m.Put(&store.Item{ID: "l4", Kind: "lead", Title: "L", Parent: "ghost", Rank: "a"})
	}, []string{
		"* l1  more-than-one  d has one lead, and l0 is the first",
		"* l2  more-than-one  d has one lead, and l0 is the first",
		"  l3  missing-parent  parent ghost names no item; shown at the root",
		"* l3  more-than-one  ghost has one lead, and l4 is the first",
		"  l4  missing-parent  parent ghost names no item; shown at the root",
	}},
	{"items out of place", func(m *store.Model) {
		m.Items["f1"].Parent, m.Items["s2"].Parent, m.Items["l1"].Parent = "d", "m", "s1"
		m.Put(&store.Item{ID: "f3", Kind: "feature", Title: "F3", Parent: "f2", Rank: "a", Status: "idea"})
		m.Put(&store.Item{ID: "f4", Kind: "feature", Title: "F4", Parent: "f3", Rank: "a", Status: "idea"})
		m.Put(&store.Item{ID: "t2", Kind: "task", Title: "T2", Parent: "s1", Rank: "a", Status: "idea"})
	}, []string{
		"* f1  bad-place  feature may sit at the root or under feature or module, to 3 levels",
		"* f4  bad-place  feature may sit at the root or under feature or module, to 3 levels",
		"* l1  bad-place  lead may sit at the root or under doc or module",
		"* s2  bad-place  section may sit at under doc or page or section, to 5 levels",
		"* t2  bad-place  task may sit at the root or under any item but module, doc, section",
	}},
	{"bodies that refer to no item or hold merge markers", func(m *store.Model) {
		m.Items["d"].Body += " [[ghost]] [[old-k]] `[[nope]]` [[Ghost]]"
		m.Items["t"].Body = "[[ghost]]\n<<<<<<< ours\nx\n=======\ny\n>>>>>>> theirs"
		m.Items["k"].Body = "<<<<<<<no space"
	}, []string{
		"  d  missing-ref-target  the body refers to ghost, which is no item",
		"  t  merge-markers  the body holds merge markers",
		"  t  missing-ref-target  the body refers to ghost, which is no item",
	}},
	{"a loop and a missing parent together", func(m *store.Model) {
		m.Items["f1"].Parent, m.Items["f2"].Parent = "f2", "f1"
		m.Items["c"].Parent = "ghost"
		delete(m.Items, "o")
	}, []string{
		"  c  missing-parent  parent ghost names no item; shown at the root",
		"  e  missing-parent  parent o names no item; shown at the root",
		"  f1  parent-loop  the item is its own ancestor",
		"  f2  parent-loop  the item is its own ancestor",
	}},
	{"invalid on and must-pass link result values", func(m *store.Model) {
		m.Version = 2
		m.Items["t"].On = []string{"checkpoint"}
		m.Items["k"].Links = append(m.Items["k"].Links, store.Link{Type: "relates", Target: "f1"})
		m.Items["k"].SetLinkValue(store.Link{Type: "relates", Target: "f1"}, store.ResultKey, "met")
		m.Put(&store.Item{ID: "ts", Kind: "taskset", Title: "TS", Parent: "m", Rank: "f", On: []string{"module", "checkpoint"}})
		m.Items["f1"].Links = append(m.Items["f1"].Links, store.Link{Type: "must-pass", Target: "ts"})
		m.Items["f1"].SetLinkValue(store.Link{Type: "must-pass", Target: "ts"}, store.ResultKey, "bogus")
	}, []string{
		"* f1  unknown-result  link must-pass ts: result \"bogus\" is not one of: met, missed",
		"* k  bad-field  link relates f1 takes no result",
		"* t  bad-field  kind task takes no on",
		"* ts  bad-field  on \"module\" is not one of: feature, issue, bug, task, screen, story, checkpoint, milestone, release",
	}},
}

func linesOf(ps []Problem) []string {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		mark := " "
		if p.Preset {
			mark = "*"
		}
		out = append(out, mark+" "+p.String())
	}
	return out
}

func TestProblemsOfBrokenStores(t *testing.T) {
	for _, c := range brokenCases {
		t.Run(c.name, func(t *testing.T) {
			m := healthy()
			c.breaks(m)
			x, err := Build(m, preset.V1)
			if err != nil {
				t.Fatal(err)
			}
			ps, err := x.Problems()
			if err != nil {
				t.Fatal(err)
			}
			if got := linesOf(ps); !slices.Equal(got, c.want) {
				t.Errorf("got:\n%q\nwant:\n%q", got, c.want)
			}
		})
	}
}
