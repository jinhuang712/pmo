package cli

import (
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// The forms that agents reach for, from other tools or from other commands of pmo. A form is taken when it has one
// meaning only; otherwise the error names the form that pmo takes.

// roadWords name the road: the kinds that wait for one another, a checkpoint, a milestone and a release.
var roadWords = []string{"roadmap", "road"}

// kindsOf reads words as kinds: a kind, its plural, or a word for the road. It gives the kinds and the words that
// are none of these.
func (c *call) kindsOf(words []string) (kinds, rest []string) {
	known := c.p.KindNames()
	for _, w := range words {
		switch {
		case slices.Contains(known, w):
			kinds = append(kinds, w)
		case slices.Contains(roadWords, w):
			lt, _ := c.p.LinkType(c.p.WaitLink)
			kinds = append(kinds, lt.From...)
		case strings.HasSuffix(w, "s") && slices.Contains(known, strings.TrimSuffix(w, "s")):
			kinds = append(kinds, strings.TrimSuffix(w, "s"))
		default:
			rest = append(rest, w)
		}
	}
	return kinds, rest
}

// foreignStatuses are the words of other tools for a status, with what pmo calls it. A word with one meaning in pmo
// is taken; the others are refused with the statuses they could mean.
var foreignStatuses = map[string]string{
	"in_progress": "building", "in-progress": "building", "doing": "building", "wip": "building",
	"proposed": "idea (not agreed yet) or agreed (agreed and not specced)",
	"draft":    "idea (not agreed yet) or specced (written down, not built)",
	"todo":     "idea or agreed",
	"backlog":  "idea or agreed",
	"done":     "claimed (said to be done) or verified (proven)",
	"closed":   "verified, not-planned or archived",
	"open":     "idea, agreed, specced or building, and a read takes --open for all of them",
}

// statusOf gives the status that a word names, or an error that names the statuses of pmo it could mean. A status
// that is not one fails with exit code 1, as a value that the preset does not have always did.
func (c *call) statusOf(word string) (string, error) {
	if slices.Contains(c.p.StatusNames(), word) {
		return word, nil
	}
	means, ok := foreignStatuses[strings.ToLower(word)]
	if ok && slices.Contains(c.p.StatusNames(), means) {
		return means, nil
	}
	known := strings.Join(c.p.StatusNames(), ", ")
	if ok {
		return "", fail("status %q is not one of pmo's; pmo says %s. The statuses: %s", word, means, known)
	}
	return "", fail("status %q is not one of: %s", word, known)
}

// statusesOf reads the values of --status: "open" is --open, and every other word goes through statusOf.
func (c *call) statusesOf(words []string) (statuses []string, open bool, err error) {
	for _, w := range words {
		if strings.EqualFold(w, "open") {
			open = true
			continue
		}
		s, err := c.statusOf(w)
		if err != nil {
			return nil, false, err
		}
		statuses = append(statuses, s)
	}
	if open && len(words) > 1 {
		return nil, false, usageErr("--status: open is no status, and beside another status it keeps nothing; give --open on its own")
	}
	return statuses, open, nil
}

// priorityOf gives the priority of the preset that a word names in any case, such as p0 for P0.
func (c *call) priorityOf(word string) string {
	for _, p := range c.p.Priorities {
		if strings.EqualFold(p, word) {
			return p
		}
	}
	return word
}

// linkTypeOf reads a link type, or the name of its other end, such as shaped-by for shapes, which `pmo show` prints.
// The second gives true when the ends are to be swapped.
func (c *call) linkTypeOf(name string) (string, bool) {
	for _, lt := range c.p.LinkTypes {
		if lt.Inverse == name && lt.Inverse != lt.Name {
			return lt.Name, true
		}
	}
	return name, false
}

// setFields are the fields that `pmo set` changes.
var setFields = []string{
	"title", "summary", "status", "proof", "note", "priority", "class", "effort", "target", "value", "result", "path",
	"scope", "on", "kind", "parent",
}

// setValueFlags are non-field flags of `pmo set` whose next argument is a value, never a field name.
var setValueFlags = []string{"-C", "--C", "--select", "-select", "--body", "-body", "--append", "-append"}

// assignsOf reads the changes of `pmo set` in the forms an agent reaches for: field=value, --field value, --field=value,
// and a field followed by its value. A word that is a field and has no = takes the next word as its value.
func assignsOf(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return append(out, args[i:]...)
		}
		if slices.Contains(setValueFlags, a) && i+1 < len(args) {
			out = append(out, a, args[i+1])
			i++
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(a, "-"), "-"), "=")
		isField := slices.Contains(setFields, name)
		switch {
		case strings.HasPrefix(a, "-") && isField && hasValue:
			out = append(out, name+"="+value)
		case isField && !hasValue && i+1 < len(args):
			out = append(out, name+"="+args[i+1])
			i++
		default:
			out = append(out, a)
		}
	}
	return out
}

// readListWords reads the kinds that a list names as words, as `pmo list decision` does, and those of --kind.
func (c *call) readListWords(q *engine.ListRequest, pos, kinds []string) error {
	named, rest := c.kindsOf(pos)
	if len(rest) > 0 {
		return usageErr("list: %q is not a kind; list takes no other word, and --in <id> keeps what is under an item", rest[0])
	}
	flagged, unknown := c.kindsOf(kinds)
	q.Kinds = slices.Concat(flagged, unknown, named) // an unknown kind is refused with the kinds there are
	return nil
}

// listIn lists what is under each of the items, in the order they are named, each item once.
func (c *call) listIn(q engine.ListRequest, ins []string) ([]engine.Row, error) {
	if len(ins) < 2 {
		if len(ins) == 1 {
			q.In = ins[0]
		}
		return c.engine().List(q)
	}
	var rows []engine.Row
	seen := map[string]bool{}
	for _, in := range ins {
		q.In = in
		some, err := c.engine().List(q)
		if err != nil {
			return nil, err
		}
		for _, r := range some {
			if !seen[r.ID] {
				seen[r.ID] = true
				rows = append(rows, r)
			}
		}
	}
	return rows, nil
}

// treeWords reads the words of a tree: kinds, their plurals and a word for the road, and one ID, which is the same
// as --in, such as `pmo tree cli` for the sections of the doc cli.
func (c *call) treeWords(q *engine.TreeRequest, words []string) error {
	kinds, rest := c.kindsOf(words)
	q.Kinds = kinds
	switch {
	case len(rest) == 0:
		return nil
	case len(rest) > 1 || q.In != "":
		return usageErr("tree: expected kinds and at most one ID, which is the same as --in; %q is neither a kind nor the one ID", rest[len(rest)-1])
	}
	if _, err := c.engine().Show(rest[0]); err != nil {
		return usageErr("tree: %q is neither a kind (%s) nor an item", rest[0], strings.Join(c.p.KindNames(), ", "))
	}
	q.In = rest[0]
	return nil
}
