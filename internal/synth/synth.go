// Package synth builds a large store for measuring speed: modules, many docs with sections, and the items of a project,
// with bodies of a realistic size. The same spec always gives the same bytes.
package synth

import (
	"fmt"
	"strings"

	"github.com/jinhuang712/pmo/internal/rank"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/testutil"
)

// Spec says how large the store is.
type Spec struct {
	Modules   int
	Docs      int
	Items     int // in all, with the modules and the docs
	BodyBytes int // about this much body for each item
}

// Large is about the size of a real project loaded into pmo: 5,600 items, 530 of them docs, in 4 modules.
var Large = Spec{Modules: 4, Docs: 530, Items: 5600, BodyBytes: 1300}

var words = strings.Fields("the item store doc section render module feature checkpoint issue merge rank path " +
	"status title body link tag class effort docs write read file line change always never when each after before " +
	"project command agent person reader view index number heading anchor generated comment folder branch git")

// Store builds the store of the spec.
func Store(s Spec) []byte {
	g := &gen{spec: s, rng: testutil.NewRng(1), m: store.New()}
	g.build()
	return g.m.Bytes()
}

type gen struct {
	spec  Spec
	rng   *testutil.Rng
	m     *store.Model
	ranks map[string]string // the last rank under each parent
	ids   []string
}

func (g *gen) build() {
	g.ranks = map[string]string{}
	modules := make([]string, g.spec.Modules)
	for i := range modules {
		modules[i] = fmt.Sprintf("module-%d", i+1)
		g.add(&store.Item{ID: modules[i], Kind: "module", Title: fmt.Sprintf("Module %d", i+1), Path: fmt.Sprintf("docs/m%d", i+1)})
	}
	sectionsPerDoc := (g.spec.Items - g.spec.Modules - g.spec.Docs - g.spec.Items/8) / max(g.spec.Docs, 1)
	for d := range g.spec.Docs {
		g.addDoc(d, modules[d%len(modules)], sectionsPerDoc)
	}
	g.addProjectItems(modules)
	g.addReferences()
}

func (g *gen) addDoc(n int, module string, sections int) {
	id := fmt.Sprintf("doc-%04d", n)
	g.add(&store.Item{
		ID: id, Kind: "doc", Title: fmt.Sprintf("Doc number %d", n), Parent: module,
		Path: fmt.Sprintf("docs/m%s/doc-%04d.md", module[len(module)-1:], n), Body: g.body(),
	})
	var open []string
	for s := range sections {
		sid := fmt.Sprintf("%s-s%d", id, s)
		parent := id
		if len(open) > 0 && g.rng.Intn(3) == 0 && len(open) < 4 {
			parent = open[len(open)-1]
		} else {
			open = open[:0]
		}
		g.add(&store.Item{ID: sid, Kind: "section", Title: fmt.Sprintf("Section %d of doc %d", s, n), Parent: parent, Body: g.body()})
		open = append(open, sid)
	}
}

// addProjectItems adds features, checkpoints, issues, bugs and tasks until the store has the size of the spec.
func (g *gen) addProjectItems(modules []string) {
	kinds := []string{"feature", "checkpoint", "issue", "bug", "task"}
	statuses := []string{"idea", "agreed", "specced", "building", "claimed", "verified"}
	for n := 0; len(g.m.Items) < g.spec.Items; n++ {
		kind := kinds[n%len(kinds)]
		it := &store.Item{
			ID: fmt.Sprintf("%s-%d", kind, n), Kind: kind, Title: fmt.Sprintf("A %s about %s", kind, words[n%len(words)]),
			Status: statuses[g.rng.Intn(len(statuses))], Body: g.body(),
		}
		if n%3 != 0 && kind != "task" {
			it.Parent = modules[n%len(modules)]
		}
		if n%4 == 0 {
			it.Priority = []string{"P0", "P1", "P2", "P3"}[n%4]
		}
		if kind == "feature" && n%2 == 0 {
			it.Class, it.Effort = "magical", "M"
		}
		if n%5 == 0 {
			it.Tags = []string{words[n%len(words)], "common"}
		}
		g.add(it)
	}
}

// addReferences gives some bodies a reference to another item, some a link, and some items a former ID.
func (g *gen) addReferences() {
	for i, id := range g.ids {
		it := g.m.Items[id]
		other := g.ids[g.rng.Intn(len(g.ids))]
		if i%7 == 0 {
			it.Body += "\n\nSee [[" + other + "]] and `[[" + g.ids[0] + "]]` for more."
		}
		if i%40 == 0 && it.Kind == "feature" {
			it.Links = append(it.Links, store.Link{Type: "relates", Target: other})
		}
		if i%100 == 0 {
			it.Was = []string{fmt.Sprintf("old-name-%d", i)}
		}
	}
}

func (g *gen) add(it *store.Item) {
	last := g.ranks[it.Parent]
	next, err := rank.Between(last, "")
	if err != nil {
		panic(err)
	}
	g.ranks[it.Parent] = next
	it.Rank = next
	g.m.Put(it)
	g.ids = append(g.ids, it.ID)
}

// body makes a few paragraphs of about the size the spec says, with a code block now and then.
func (g *gen) body() string {
	var b strings.Builder
	for b.Len() < g.spec.BodyBytes {
		for range 12 + g.rng.Intn(12) {
			b.WriteString(words[g.rng.Intn(len(words))])
			b.WriteByte(' ')
		}
		b.WriteString("end.\n\n")
		if g.rng.Intn(9) == 0 {
			b.WriteString("```\ncode " + words[g.rng.Intn(len(words))] + "\n```\n\n")
		}
	}
	return strings.TrimSpace(b.String())
}
