package render

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// bullet writes one line of a link list.
func (g *gen) bullet(e index.Edge) string {
	var line string
	if e.Missing() {
		line = "- `" + e.OtherID + "` (missing)"
	} else {
		line = "- "
		if e.Other.Status != "" {
			line += g.p.Mark(e.Other.Status) + " "
		}
		line += g.itemRef(e.Other)
	}
	if e.Trigger != "" {
		line += " (" + asText(e.Trigger) + ")"
	}
	return line
}

func (g *gen) linkBlocks(id string) []string {
	out, in := g.out[id], g.in[id]
	var blocks []string
	add := func(label string, edges []index.Edge) {
		if len(edges) == 0 {
			return
		}
		lines := []string{fmt.Sprintf("**%s** (%d):", label, len(edges)), ""}
		for _, e := range edges {
			lines = append(lines, g.bullet(e))
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
	}
	for _, lt := range g.p.LinkTypes {
		fwd, back := ofType(out, lt.Name), ofType(in, lt.Name)
		if lt.Inverse == lt.Name {
			add(capital(lt.Name), union(fwd, back))
			continue
		}
		add(capital(lt.Name), fwd)
		add(capital(lt.Inverse), back)
	}
	for _, typ := range g.unknownTypes(out, in) {
		add(capital(typ), ofType(out, typ))
		add(capital(typ)+" (incoming)", ofType(in, typ))
	}
	return blocks
}

// unknownTypes lists the link types the preset does not know, sorted.
func (g *gen) unknownTypes(lists ...[]index.Edge) []string {
	var types []string
	for _, l := range lists {
		for _, e := range l {
			if _, ok := g.p.LinkType(e.Type); !ok && !slices.Contains(types, e.Type) {
				types = append(types, e.Type)
			}
		}
	}
	slices.Sort(types)
	return types
}

func ofType(edges []index.Edge, typ string) []index.Edge {
	var out []index.Edge
	for _, e := range edges {
		if e.Type == typ {
			out = append(out, e)
		}
	}
	return out
}

// union merges two lists of one symmetric type, without repeats, in tree order.
func union(a, b []index.Edge) []index.Edge {
	var out []index.Edge
	seen := map[string]bool{}
	for _, e := range slices.Concat(a, b) {
		if !seen[e.OtherID] {
			seen[e.OtherID] = true
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, func(x, y index.Edge) int {
		switch {
		case x.Other.Placed() != y.Other.Placed():
			if x.Other.Placed() {
				return -1
			}
			return 1
		case x.Other.Order != y.Other.Order:
			return strings.Compare(x.Other.Order, y.Other.Order)
		}
		return strings.Compare(x.OtherID, y.OtherID)
	})
	return out
}

// capital turns "delivered-by" into "Delivered by".
func capital(name string) string {
	s := preset.Display(name)
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
