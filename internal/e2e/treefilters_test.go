package e2e

import (
	"strings"
	"testing"
)

// treeFiltersSetup has items that differ by every field that list and tree filter by, with a parent and its children.
const treeFiltersSetup = `
add objective "Quality" --id obj
add eval "Latency" --id fast --in obj
add feature "Parent" --id parent --priority P1 --class must-have --effort M
add feature "Child" --id child --in parent --status building --priority P0 --effort S
add feature "Done child" --id done-child --in parent --status verified --proof TestDone
add issue "Ask" --id ask --class discussion --priority P2
add issue "Do" --id do
set fast target="10 ms" value="12 ms" result=missed proof="run 3"
set do note="ask about the scope"
`

// TestATreeFiltersByTheFieldsAListFiltersBy pins that tree keeps the items that list keeps with each field filter, and
// draws a kept item whose parent is not kept as a root, while --by and --limit stay with list.
func TestATreeFiltersByTheFieldsAListFiltersBy(t *testing.T) {
	t.Parallel()
	fixture := newProject(t)
	fixture.pmoInOK(treeFiltersSetup, "batch")
	p := fixture.inProcess()
	for _, c := range []struct {
		filter      []string
		want, count string
	}{
		{[]string{"--status", "building"}, "🟨 Child\n", "1\n"},
		{[]string{"--status", "building,verified"}, "🟨 Child\n✅ Done child\n", "2\n"},
		{[]string{"--priority", "P0,P1"}, "💭 Parent\n  🟨 Child\n", "2\n"},
		{[]string{"--class", "todo"}, "💭 Do\n", "1\n"},
		{[]string{"--class", "normal"}, "🟨 Child\n✅ Done child\n", "2\n"},
		{[]string{"--effort", "S"}, "🟨 Child\n", "1\n"},
		{[]string{"--result", "missed"}, "❌ Latency\n", "1\n"},
		{[]string{"--note", ":any"}, "💭 Do\n", "1\n"},
		{[]string{"--proof", ":any"}, "❌ Latency\n✅ Done child\n", "2\n"},
		{[]string{"--value", ":any"}, "❌ Latency\n", "1\n"},
		{[]string{"--missing", "class"}, "💭 Do\n", "1\n"},
	} {
		if got := p.pmoOK(append([]string{"tree", "--titles", "--no-ids"}, c.filter...)...); got != c.want {
			t.Errorf("tree %v:\n%s\nwant:\n%s", c.filter, got, c.want)
		}
		for _, cmd := range []string{"tree", "list"} {
			if got := p.pmoOK(append([]string{cmd, "--count"}, c.filter...)...); got != c.count {
				t.Errorf("%s --count %v: %q, want %q", cmd, c.filter, got, c.count)
			}
		}
	}
	for _, flag := range []string{"--by", "--limit"} {
		if r := p.pmo("tree", flag, "2"); r.code != 2 || !strings.Contains(r.err, flag) {
			t.Errorf("tree %s: exit %d, stderr %q", flag, r.code, r.err)
		}
	}
}
