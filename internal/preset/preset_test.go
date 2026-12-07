package preset

import "testing"

func TestV1IsConsistent(t *testing.T) {
	for _, d := range V1.Docs {
		if _, ok := V1.Kind(d.Kind); !ok {
			t.Errorf("doc %s shows unknown kind %s", d.File, d.Kind)
		}
	}
	for _, k := range V1.Kinds {
		for _, u := range k.Under {
			if _, ok := V1.Kind(u); !ok {
				t.Errorf("kind %s sits under unknown kind %s", k.Name, u)
			}
		}
	}
	for _, l := range V1.LinkTypes {
		for _, k := range append(append([]string{}, l.From...), l.To...) {
			if _, ok := V1.Kind(k); !ok {
				t.Errorf("link %s names unknown kind %s", l.Name, k)
			}
		}
	}
	if V1.FirstStatus() != "idea" || V1.Mark("verified") != "✅" || V1.Mark("zzz") != "?" {
		t.Error("statuses")
	}
}

func TestCheckSit(t *testing.T) {
	cases := []struct {
		kind, parent string
		depth        int
		ok           bool
	}{
		{"feature", "", 1, true},
		{"feature", "feature", 3, true},
		{"feature", "feature", 4, false},
		{"feature", "checkpoint", 2, false},
		{"feature", "task", 2, false},
		{"checkpoint", "checkpoint", 2, true},
		{"checkpoint", "checkpoint", 3, false},
		{"issue", "", 1, true},
		{"issue", "feature", 2, false},
		{"bug", "bug", 2, false},
		{"task", "feature", 9, true},
		{"task", "", 1, true},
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
		{"delivers", "feature", "feature", false},
		{"blocks", "bug", "task", true},
		{"relates", "feature", "", true},
		{"nonsense", "feature", "feature", false},
	}
	for _, c := range cases {
		if got := V1.CheckLink(c.typ, c.from, c.to); (got == "") != c.ok {
			t.Errorf("%s %s->%s: ok=%v, rule=%q", c.typ, c.from, c.to, c.ok, got)
		}
	}
}
