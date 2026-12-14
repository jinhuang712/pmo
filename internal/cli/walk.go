package cli

import (
	"strconv"

	"github.com/jinhuang712/pmo/internal/engine"
)

// walkFlags adds --from, --follow and --depth, which follow the relations between items, and gives the walk they
// ask for once the flags are parsed.
func (c *call) walkFlags(follows string) func() (engine.Walk, error) {
	var from, follow stringList
	var depth string
	c.fs.Var(&from, "from", "with --follow, the items to start from; a comma separates several")
	c.fs.Var(&follow, "follow", follows+"; a relation is named as show names it, such as waits-for, awaited-by, delivers, children or parent, and a comma separates several")
	c.fs.StringVar(&depth, "depth", "", "with --follow, follow at most this many steps; all, the default, follows as far as the relations lead")
	return func() (engine.Walk, error) {
		w := engine.Walk{From: from, Follow: follow}
		if depth == "" || depth == "all" {
			return w, nil
		}
		n, err := strconv.Atoi(depth)
		if err != nil || n < 1 {
			return w, usageErr("--depth takes a count of steps above 0, or all, not %q", depth)
		}
		w.Depth = n
		return w, nil
	}
}

// walkNotes says of an item in a tree that follows relations what the tree does not draw below it.
func walkNotes(n *engine.TreeNode) string {
	s := ""
	if why := waitWhy[n.Why]; why != "" {
		s = "  (" + why + ")"
	}
	switch {
	case n.Loop:
		s += "  (loops back to an item above)"
	case n.Shared:
		s += "  (drawn above)"
	case n.Cut:
		s += "  (more past --depth)"
	}
	return s
}

// waitWhy says why a wait that no link records holds.
var waitWhy = map[string]string{"place": "by place", "shipped": "shipped"}
