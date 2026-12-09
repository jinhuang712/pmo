package index

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/synth"
	"github.com/jinhuang712/pmo/internal/testutil"
)

// mutator breaks a model in one way, choosing with the generator.
type mutator struct {
	name string
	fn   func(g *breaker)
}

// breaker mutates one model.
type breaker struct {
	m   *store.Model
	rng *testutil.Rng
	log []string
}

func (g *breaker) ids() []string { return g.m.IDs() }

func (g *breaker) pick() *store.Item {
	ids := g.ids()
	return g.m.Items[ids[g.rng.Intn(len(ids))]]
}

func (g *breaker) one(vals ...string) string { return vals[g.rng.Intn(len(vals))] }

func (g *breaker) note(format string, args ...any) {
	g.log = append(g.log, fmt.Sprintf(format, args...))
}

var allKinds = func() []string {
	var out []string
	for _, k := range preset.V1.Kinds {
		out = append(out, k.Name)
	}
	return out
}()

var allLinks = func() []string {
	var out []string
	for _, l := range preset.V1.LinkTypes {
		out = append(out, l.Name, l.Inverse)
	}
	return append(out, "bogus", "Relates")
}()

var mutators = []mutator{
	{"remove", func(g *breaker) {
		it := g.pick()
		if len(g.m.Items) > 1 {
			delete(g.m.Items, it.ID)
			g.note("remove %s", it.ID)
		}
	}},
	{"ghost parent", func(g *breaker) {
		it := g.pick()
		it.Parent = g.one("ghost", "Ghost", it.ID+"x")
		g.note("parent %s", it.ID)
	}},
	{"parent", func(g *breaker) { a, b := g.pick(), g.pick(); a.Parent = b.ID; g.note("parent %s %s", a.ID, b.ID) }},
	{"self loop", func(g *breaker) { a := g.pick(); a.Parent = a.ID; g.note("self %s", a.ID) }},
	{"two loop", func(g *breaker) {
		a, b := g.pick(), g.pick()
		a.Parent, b.Parent = b.ID, a.ID
		g.note("loop %s %s", a.ID, b.ID)
	}},
	{"three loop", func(g *breaker) {
		a, b, c := g.pick(), g.pick(), g.pick()
		a.Parent, b.Parent, c.Parent = b.ID, c.ID, a.ID
		g.note("loop3 %s %s %s", a.ID, b.ID, c.ID)
	}},
	{"no parent", func(g *breaker) { it := g.pick(); it.Parent = ""; g.note("unparent %s", it.ID) }},
	{"ghost link", func(g *breaker) {
		it := g.pick()
		it.Links = append(it.Links, store.Link{Type: g.one(allLinks...), Target: g.one("ghost", "nobody")})
	}},
	{"link", func(g *breaker) {
		a, b := g.pick(), g.pick()
		a.Links = append(a.Links, store.Link{Type: g.one(allLinks...), Target: b.ID})
	}},
	{"same path", func(g *breaker) {
		a, b := g.pick(), g.pick()
		a.Path = g.one(b.Path, strings.ToUpper(b.Path), b.Path+"/x", "")
	}},
	{"doc path", func(g *breaker) {
		a, b := g.pick(), g.pick()
		a.Path = g.one("GOALS.md", "features.md", b.Path+"/ROADMAP.md", b.Path+"/UIUX.md", "docs/a.md")
	}},
	{"former taken", func(g *breaker) { a, b := g.pick(), g.pick(); a.Was = append(a.Was, b.ID) }},
	{"former", func(g *breaker) { a := g.pick(); a.Was = append(a.Was, g.one("old-a", "old-b")) }},
	{"parent at former", func(g *breaker) { a := g.pick(); a.Parent = g.one("old-a", "old-b", "old-name-0") }},
	{"kind", func(g *breaker) { a := g.pick(); a.Kind = g.one(append(allKinds, "bogus", "", "Feature")...) }},
	{"status", func(g *breaker) {
		a := g.pick()
		a.Status = g.one("", "idea", "on-hold", "verified", "bogus", "archived", "Idea")
	}},
	{"from", func(g *breaker) { a := g.pick(); a.From = g.one("", "idea", "on-hold", "bogus", "building") }},
	{"priority", func(g *breaker) { a := g.pick(); a.Priority = g.one("", "P0", "P9", "p1") }},
	{"class", func(g *breaker) { a := g.pick(); a.Class = g.one("", "magical", "todo", "verdict", "bogus") }},
	{"effort", func(g *breaker) { a := g.pick(); a.Effort = g.one("", "S", "XXL", "m") }},
	{"eval fields", func(g *breaker) {
		a := g.pick()
		a.Target, a.Value, a.Result, a.Proof = g.one("", "1"), g.one("", "2"), g.one("", "met", "missed", "bogus"), g.one("", "a test")
	}},
	{"required", func(g *breaker) {
		a := g.pick()
		switch g.rng.Intn(4) {
		case 0:
			a.Title = ""
		case 1:
			a.Rank = ""
		case 2:
			a.Kind = ""
		default:
			a.Path = ""
		}
	}},
	{"second lead", func(g *breaker) {
		a := g.pick()
		for i := range 1 + g.rng.Intn(3) {
			id := fmt.Sprintf("lead-%s-%d", a.ID, i)
			g.m.Put(&store.Item{ID: id, Kind: "lead", Title: "Lead", Parent: g.one(a.ID, "ghost"), Rank: g.one("a", "b", "a")})
		}
	}},
	{"ref", func(g *breaker) {
		a, b := g.pick(), g.pick()
		a.Body += g.one("\n\n[[ghost]]", "\n\n[["+b.ID+"]]", "\n\n[[old-a]] and [[ghost]] and [[Ghost]]", "\n\n`[[nope]]`")
	}},
	{"add item", func(g *breaker) {
		id := fmt.Sprintf("new-%d", len(g.m.Items))
		g.m.Put(&store.Item{ID: id, Kind: g.one(append(allKinds, "eval", "eval")...), Title: "New", Rank: g.one("a", "m", ""),
			Parent: g.pick().ID, Result: g.one("", "met", "bogus"), Value: g.one("", "3"), Target: g.one("", "4"),
			Class: g.one("", "verdict", "todo", "magical"), Status: g.one("", "idea"), Path: g.one("", "docs/n.md")})
		g.note("add %s", id)
	}},
	{"markers", func(g *breaker) { a := g.pick(); a.Body += "\n<<<<<<< ours\nx\n>>>>>>> theirs" }},
}

// baseModels are the stores that the mutations start from.
func baseModels(t testing.TB) []*store.Model {
	specs := []synth.Spec{
		{Modules: 1, Docs: 1, Items: 8, BodyBytes: 20},
		{Modules: 2, Docs: 3, Items: 30, BodyBytes: 40},
		{Modules: 3, Docs: 6, Items: 90, BodyBytes: 40},
	}
	var out []*store.Model
	for _, s := range specs {
		m, err := store.Parse(synth.Store(s))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, m)
	}
	m, err := store.Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	return append(out, m)
}

// mutate breaks a copy of the model with a few seeded mutations.
func mutate(m *store.Model, seed uint64) (*store.Model, []string) {
	g := &breaker{m: m.Copy(), rng: testutil.NewRng(seed)}
	for range 1 + g.rng.Intn(6) {
		mu := mutators[g.rng.Intn(len(mutators))]
		g.note("%s", mu.name)
		mu.fn(g)
	}
	return g.m, g.log
}

func TestGoCheckerAgreesWithSQL(t *testing.T) {
	const perBase = 2500
	compared, problems := 0, 0
	codes := map[string]int{}
	for b, base := range baseModels(t) {
		for s := range perBase {
			m, log := mutate(base, uint64(b*perBase+s+1))
			x, err := Build(m, preset.V1)
			if err != nil {
				t.Fatal(err)
			}
			want, err := legacyProblems(x)
			if err != nil {
				t.Fatal(err)
			}
			got, err := x.Problems()
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("base %d seed %d %v:\n go:  %v\n sql: %v", b, s, log, got, want)
			}
			compared++
			problems += len(want)
			for _, p := range want {
				codes[p.Code]++
			}
		}
	}
	t.Logf("compared %d stores, %d problems %v", compared, problems, codes)
}
