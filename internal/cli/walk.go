package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// walkFlags adds --from, --follow and --depth, which follow the relations between items, and gives the walk they
// ask for once the flags are parsed.
func (c *call) walkFlags(follows string) func() (engine.Walk, error) {
	var from, follow stringList
	var depth string
	c.fs.Var(&from, "from", "with --follow, the items to start from; a comma separates several")
	c.fs.Var(&follow, "follow", follows+"; a relation is named as show names it, such as waits-for, awaited-by, delivers, owns, owned-by, children or parent, and a comma separates several")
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

// waitWhy says why a wait that no link records holds, or when a standing taskset duty began.
var waitWhy = map[string]string{
	"place":               "by place",
	"shipped":             "shipped",
	"at-acceptance":       "applied at acceptance",
	"after-acceptance":    "added or broadened after acceptance; applies if closed today",
	"history-unavailable": "history unavailable",
}

// noteEmptyWalk says on stderr why a walk from one start kept nothing: nothing follows the start along the relations,
// or what follows matches none of the filters, so that an empty answer is not read as one or the other. The start is
// named by its ID, or by its title under --no-ids.
func (c *call) noteEmptyWalk(w engine.Walk) error {
	if len(w.From) != 1 || len(w.Follow) == 0 {
		return nil
	}
	all, err := c.engine().List(engine.ListRequest{Walk: w})
	if err != nil {
		return err
	}
	start, along := c.named(w.From[0]), strings.Join(w.Follow, ",")
	if len(all) == 0 {
		_, _ = fmt.Fprintf(c.env.Stderr, "pmo: note: nothing follows %s along %s\n", start, along)
		return nil
	}
	verb := "follow"
	if len(all) == 1 {
		verb = "follows"
	}
	_, _ = fmt.Fprintf(c.env.Stderr, "pmo: note: %s %s %s along %s, and none matches the filters\n", plural(len(all), "item", "items"), verb, start, along)
	return nil
}
