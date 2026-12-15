package preset

import (
	"slices"
	"testing"
)

func TestV1IsConsistent(t *testing.T) {
	for _, d := range V1.Docs {
		for _, part := range d.Parts {
			if _, ok := V1.Kind(part.Kind); !ok {
				t.Errorf("doc %s shows unknown kind %s", d.File, part.Kind)
			}
		}
	}
	roles := map[Role]int{}
	for _, k := range V1.Kinds {
		roles[k.Role]++
		for _, u := range k.Under {
			if _, ok := V1.Kind(u); !ok {
				t.Errorf("kind %s sits under unknown kind %s", k.Name, u)
			}
		}
		if k.Role != "" && roles[k.Role] > 1 {
			t.Errorf("two kinds have the role %s", k.Role)
		}
	}
	for _, l := range V1.LinkTypes {
		for _, k := range append(append(append([]string{}, l.From...), l.To...), l.ToNot...) {
			if _, ok := V1.Kind(k); !ok {
				t.Errorf("link %s names unknown kind %s", l.Name, k)
			}
		}
	}
	if V1.FirstStatus() != "idea" || V1.Mark("verified") != "✅" || V1.Mark("zzz") != "?" {
		t.Error("statuses")
	}
	if V1.KindOfRole(RoleModule) != "module" || V1.KindOfRole(RoleDoc) != "doc" || V1.KindOfRole(RoleSection) != "section" {
		t.Error("roles")
	}
	if d, part, ok := V1.DocOf("bug"); !ok || d.File != "ISSUES.md" || part.Title != "Bugs" {
		t.Errorf("DocOf(bug) = %v %v %v", d, part, ok)
	}
	if _, _, ok := V1.DocOf("task"); ok {
		t.Error("a task has no doc yet")
	}
	if V1.HasStatus("page") || V1.HasStatus("lead") || V1.HasStatus("doc") || V1.HasStatus("section") || V1.HasStatus("module") || !V1.HasStatus("feature") || !V1.HasStatus("task") {
		t.Error("which kinds have a status")
	}
}

func TestCheckSit(t *testing.T) {
	cases := []struct {
		kind, parent string
		depth        int
		ok           bool
	}{
		{"feature", "", 1, true},
		{"feature", "module", 1, true},
		{"feature", "feature", 3, true},
		{"feature", "feature", 4, false},
		{"feature", "checkpoint", 2, false},
		{"feature", "task", 2, false},
		{"checkpoint", "checkpoint", 2, false},
		{"checkpoint", "module", 1, true},
		{"issue", "", 1, true},
		{"issue", "module", 1, true},
		{"issue", "feature", 2, false},
		{"bug", "bug", 2, false},
		{"task", "feature", 9, true},
		{"task", "", 1, true},
		{"task", "module", 1, false},
		{"task", "doc", 1, false},
		{"task", "section", 1, false},
		{"module", "", 1, true},
		{"module", "module", 2, false},
		{"doc", "", 1, true},
		{"doc", "module", 1, true},
		{"doc", "doc", 2, false},
		{"doc", "feature", 2, false},
		{"section", "", 1, false},
		{"section", "doc", 1, true},
		{"section", "section", 5, true},
		{"section", "section", 6, false},
		{"section", "feature", 1, false},
		{"section", "page", 1, true},
		{"page", "", 1, true},
		{"page", "module", 1, true},
		{"page", "doc", 2, false},
		{"lead", "doc", 1, true},
		{"lead", "module", 1, true},
		{"lead", "page", 1, false},
		{"lead", "", 1, true},
		{"lead", "section", 1, false},
		{"task", "page", 1, true},
		{"task", "lead", 1, true},
	}
	for _, c := range cases {
		if got := V1.CheckSit(c.kind, c.parent, c.depth); (got == "") != c.ok {
			t.Errorf("%s under %q at %d: ok=%v, rule=%q", c.kind, c.parent, c.depth, c.ok, got)
		}
	}
}

func TestCheckLink(t *testing.T) {
	cases := []struct {
		typ, from, to string
		ok            bool
	}{
		{"delivers", "checkpoint", "feature", true},
		{"delivers", "checkpoint", "task", true},
		{"delivers", "checkpoint", "module", false},
		{"delivers", "checkpoint", "doc", false},
		{"delivers", "checkpoint", "section", false},
		{"delivers", "feature", "feature", false},
		{"blocks", "bug", "task", true},
		{"blocks", "feature", "section", true},
		{"relates", "feature", "", true},
		{"nonsense", "feature", "feature", false},
	}
	for _, c := range cases {
		if got := V1.CheckLink(c.typ, c.from, c.to); (got == "") != c.ok {
			t.Errorf("%s %s->%s: ok=%v, rule=%q", c.typ, c.from, c.to, c.ok, got)
		}
	}
}

func TestViewsReadTheirRulesFromThePreset(t *testing.T) {
	if got := V1.BoardKinds(); !slices.Equal(got, []string{"feature", "issue", "bug", "task", "screen", "story"}) {
		t.Errorf("board kinds %v", got)
	}
	if got := V1.WorkKinds(); !slices.Contains(got, "story") || slices.Contains(got, "screen") {
		t.Errorf("work kinds %v", got)
	}
	if V1.CheckpointKind() != "checkpoint" || V1.DeliveryLink != "delivers" {
		t.Error("milestone")
	}
	if got := V1.ClassKinds(); len(got) != 1 || got[0] != "feature" {
		t.Errorf("class kinds %v", got)
	}
	if !V1.IsClosed("verified") || !V1.IsClosed("not-planned") || V1.IsClosed("building") || V1.IsClosed("zzz") {
		t.Error("closed statuses")
	}
}

// A doc of the plan is read on the dashboard and with the commands, and no file is written. The others have readers outside the work.
func TestDocsOfThePlanAreTheSevenThatAreNotWritten(t *testing.T) {
	plan := map[string]bool{"GOALS.md": true, "FEATURES.md": true, "ROADMAP.md": true, "RELEASES.md": true, "ISSUES.md": true, "DECISIONS.md": true, "STORIES.md": true}
	for _, d := range V1.Docs {
		if d.Plan != plan[d.File] {
			t.Errorf("%s: Plan is %v", d.File, d.Plan)
		}
		delete(plan, d.File)
	}
	if len(plan) != 0 {
		t.Errorf("docs of the plan that the preset lacks: %v", plan)
	}
}

func TestUIUXClassesAndRoles(t *testing.T) {
	k, ok := V1.Kind("screen")
	if !ok || !slices.Equal(V1.ClassesOf(k), []string{"screen", "part", "menu", "state"}) {
		t.Errorf("screen classes: %v", V1.ClassesOf(k))
	}
	for _, role := range []string{"prototype", "built", "exploration"} {
		if !V1.ValidFileRole(role) {
			t.Errorf("missing file role %s", role)
		}
	}
	if V1.ValidFileRole("screenshot") {
		t.Error("accepted an unknown file role")
	}
}

func TestUIUXPlacement(t *testing.T) {
	for _, c := range []struct {
		kind, parent string
		depth        int
		ok           bool
	}{
		{"screen", "screen", 2, true},
		{"screen", "screen", 3, false},
		{"story", "module", 1, true},
		{"story", "screen", 1, false},
	} {
		if rule := V1.CheckSit(c.kind, c.parent, c.depth); (rule == "") != c.ok {
			t.Errorf("%s under %s at %d: %q", c.kind, c.parent, c.depth, rule)
		}
	}
}

func TestAnItemWithNoClassCountsAsTheDefaultOfItsKind(t *testing.T) {
	for _, c := range []struct{ kind, class, want string }{
		{"feature", "", "normal"},
		{"feature", "magical", "magical"},
		{"issue", "", "todo"},
		{"issue", "discussion", "discussion"},
		{"screen", "", ""},
		{"task", "", ""},
		{"nope", "", ""},
	} {
		if got := V1.ClassOf(c.kind, c.class); got != c.want {
			t.Errorf("ClassOf(%q, %q) = %q, want %q", c.kind, c.class, got, c.want)
		}
	}
}
