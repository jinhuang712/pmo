package cli

import (
	"os"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

func planAttach(c *call) (*step, error) { return c.planFiles(fileChange{c.existingFile, addFile}) }
func planDetach(c *call) (*step, error) { return c.planFiles(fileChange{c.namedFile, dropFile}) }

// fileChange is what to do with each file that a command names.
type fileChange struct {
	find  func(arg string) (string, error) // the path from the store that an argument means
	apply func(it *store.Item, file string) error
}

// each makes the change for every argument.
func (ch fileChange) each(it *store.Item, args []string) error {
	for _, arg := range args {
		file, err := ch.find(arg)
		if err != nil {
			return err
		}
		if err := ch.apply(it, file); err != nil {
			return err
		}
	}
	return nil
}

// planFiles changes the files of one item.
func (c *call) planFiles(ch fileChange) (*step, error) {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 2, -1, "<id> <file>..."); err != nil {
		return nil, err
	}
	var id string
	return &step{
		apply: func(m *store.Model, x *index.Index) error {
			var err error
			if id, err = x.Resolve(pos[0]); err != nil {
				return fail("%v", err)
			}
			return ch.each(m.Items[id], pos[1:])
		},
		show: func(x *index.Index) (string, any, error) { return showFiles(x, id) },
	}, nil
}

// existingFile is the path of a file that is there.
func (c *call) existingFile(arg string) (string, error) {
	abs, rel, err := c.underStore(arg)
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(abs); err != nil || !st.Mode().IsRegular() {
		return "", fail("%s is not a file", arg)
	}
	return rel, nil
}

// namedFile is the path of a file that may be gone.
func (c *call) namedFile(arg string) (string, error) {
	_, rel, err := c.underStore(arg)
	return rel, err
}

func addFile(it *store.Item, file string) error {
	if !slices.Contains(it.Files, file) {
		it.Files = append(it.Files, file)
		slices.Sort(it.Files)
	}
	return nil
}

func dropFile(it *store.Item, file string) error {
	i := slices.Index(it.Files, file)
	if i < 0 {
		return fail("%s does not hang on %s", file, it.ID)
	}
	it.Files = slices.Delete(it.Files, i, i+1)
	return nil
}

// showFiles prints the files of an item in order: <id>  <files>, or a dash when it has none.
func showFiles(x *index.Index, id string) (string, any, error) {
	r, ok, err := x.Get(id)
	if err != nil || !ok {
		return "", nil, fail("item %s vanished", id)
	}
	list := "-"
	if len(r.Files) > 0 {
		list = strings.Join(r.Files, ", ")
	}
	return r.ID + "  " + list + "\n", map[string]any{"id": r.ID, "files": nonNil(r.Files)}, nil
}
