package views

import (
	"maps"
	"slices"
)

// Reduced gives the relations without the steps that another path already gives, among the kept items and from the
// starts: a step from an item to another goes when a step from the same item to a third leads on to it, through kept
// items and never back through the first. The steps are weighed in the order the relations give them, and one is
// weighed against those still standing, so what each item reaches stays as it was. The page draws the waits so.
func (rs Relations) Reduced(kept, starts, rels []string) Relations {
	in := map[string]bool{}
	for _, id := range kept {
		in[id] = true
	}
	out := Relations{next: map[string]map[string][]string{}, why: rs.why}
	for rel, m := range rs.next {
		out.next[rel] = maps.Clone(m)
	}
	for _, n := range append(slices.Clone(starts), kept...) {
		dropped := rs.implied(n, rels, in)
		for _, rel := range rels {
			if out.next[rel] != nil && len(out.next[rel][n]) > 0 {
				out.next[rel][n] = slices.DeleteFunc(slices.Clone(rs.next[rel][n]), func(to string) bool { return dropped[to] })
			}
		}
	}
	return out
}

// implied finds the kept items that a step from n leads to and that another step from n leads on to as well.
func (rs Relations) implied(n string, rels []string, in map[string]bool) map[string]bool {
	var next []string
	for _, e := range rs.Next(n, rels) {
		if in[e.To] && e.To != n && !slices.Contains(next, e.To) {
			next = append(next, e.To)
		}
	}
	dropped := map[string]bool{}
	for _, p := range next {
		others := slices.DeleteFunc(slices.Clone(next), func(o string) bool { return o == p || dropped[o] })
		if rs.leadsOn(n, p, others, rels, in) {
			dropped[p] = true
		}
	}
	return dropped
}

// leadsOn reports whether the relations lead from any of the items of from to target, through kept items and never
// through n.
func (rs Relations) leadsOn(n, target string, from, rels []string, in map[string]bool) bool {
	seen := map[string]bool{n: true}
	front := slices.Clone(from)
	for _, id := range front {
		seen[id] = true
	}
	for len(front) > 0 {
		if slices.Contains(front, target) {
			return true
		}
		front = rs.keptStep(front, rels, in, seen)
	}
	return false
}

// keptStep lists the kept items that the relations lead to from the items of front in one step, each once, leaving
// out those seen, which it marks.
func (rs Relations) keptStep(front, rels []string, in, seen map[string]bool) []string {
	var next []string
	for _, id := range front {
		for _, e := range rs.Next(id, rels) {
			if in[e.To] && !seen[e.To] {
				seen[e.To] = true
				next = append(next, e.To)
			}
		}
	}
	return next
}
