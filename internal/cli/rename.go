package cli

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

func planRename(c *call) (*step, error) {
	var forget bool
	c.flags()
	c.fs.BoolVar(&forget, "forget", false, "keep no former ID")
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 2, 2, "<id> <new-id>"); err != nil {
		return nil, err
	}
	var from, title string
	to, policy := pos[1], keepFormer
	if forget {
		policy = forgetFormer
	}
	return &step{
		apply: func(m *store.Model, x *index.Index) error {
			var err error
			if from, err = x.Resolve(pos[0]); err != nil {
				return fail("%v", err)
			}
			title = m.Items[from].Title
			if !store.ValidID(to) {
				return fail("%q: %s", to, store.IDRules)
			}
			if err := checkFree(x, to, from); err != nil {
				return fail("%v", err)
			}
			renameItem(m, from, to, policy)
			return nil
		},
		show: func(*index.Index) (string, any, error) {
			return from + " -> " + to + "  " + title + "\n", map[string]string{"from": from, "to": to, "title": title}, nil
		},
	}, nil
}

// formerPolicy says whether a rename keeps the old ID as a former ID.
type formerPolicy int

const (
	keepFormer formerPolicy = iota
	forgetFormer
)

// renameItem gives an item a new ID and rewrites every parent, link and
// reference that means it. A pointer that uses a former ID of the item counts.
// Unless the policy is to forget, the old ID is kept as a former ID; renaming back to a
// former ID removes it from the list.
func renameItem(m *store.Model, from, to string, policy formerPolicy) {
	res := m.Resolver()
	it := m.Items[from]
	m.Rewrite(func(ptr string) string {
		if res.Current(ptr) == from {
			return to
		}
		return ptr
	})
	delete(m.Items, from)
	it.ID = to
	it.Was = slices.DeleteFunc(it.Was, func(w string) bool { return w == to })
	if policy == keepFormer && !slices.Contains(it.Was, from) {
		it.Was = append(it.Was, from)
	}
	m.Put(it)
}
