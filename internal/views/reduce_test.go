package views

import (
	"slices"
	"testing"
)

// relationsOf makes the relations of one kind from steps written as pairs.
func relationsOf(rel string, steps ...[2]string) Relations {
	rs := Relations{next: map[string]map[string][]string{}, why: map[[3]string]string{}}
	for _, s := range steps {
		rs.add(rel, s[0], s[1])
	}
	return rs
}

// A reduced walk keeps only the steps that no other path gives, and reaches what the full walk reaches: a step that
// a chain gives goes, a step that a loop back through the item itself gives stays, and of two items that lead to
// each other one step stays.
func TestAReducedWalkKeepsTheStepsNoOtherPathGives(t *testing.T) {
	all := []string{"a", "b", "c", "d"}
	for _, c := range []struct {
		name  string
		steps [][2]string
		from  string
		want  []string
	}{
		{"a chain", [][2]string{{"a", "b"}, {"b", "c"}, {"a", "c"}, {"c", "d"}, {"a", "d"}}, "a", []string{"b"}},
		{"a diamond", [][2]string{{"a", "b"}, {"a", "c"}, {"b", "d"}, {"c", "d"}}, "a", []string{"b", "c"}},
		{"a loop through the item", [][2]string{{"a", "b"}, {"b", "a"}, {"a", "c"}}, "a", []string{"b", "c"}},
		{"two that lead to each other", [][2]string{{"a", "b"}, {"a", "c"}, {"b", "c"}, {"c", "b"}}, "a", []string{"c"}},
	} {
		rs := relationsOf("waits-for", c.steps...)
		red := rs.Reduced(all, nil, []string{"waits-for"})
		if got := red.next["waits-for"][c.from]; !slices.Equal(got, c.want) {
			t.Errorf("%s: %s steps to %q, want %q", c.name, c.from, got, c.want)
		}
		full, reduced := rs.Reach([]string{c.from}, []string{"waits-for"}, 0), red.Reach([]string{c.from}, []string{"waits-for"}, 0)
		slices.Sort(full)
		slices.Sort(reduced)
		if !slices.Equal(full, reduced) {
			t.Errorf("%s: reaches %q, and reduced %q", c.name, full, reduced)
		}
	}
}

// A reduced walk weighs paths through kept items alone, so an item that only a path through a left-out item reaches
// keeps its own step.
func TestAReducedWalkGoesThroughKeptItemsAlone(t *testing.T) {
	rs := relationsOf("waits-for", [2]string{"a", "b"}, [2]string{"b", "c"}, [2]string{"a", "c"})
	red := rs.Reduced([]string{"a", "c"}, nil, []string{"waits-for"})
	if got := red.next["waits-for"]["a"]; !slices.Equal(got, []string{"b", "c"}) {
		t.Errorf("a steps to %q", got)
	}
}
