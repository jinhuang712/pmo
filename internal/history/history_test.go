package history

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

// The first version of a store records what a project brought to pmo, so the items in it are marked, and an item
// that a later version adds is not. An incremental walk, which starts after the first version, marks nothing.
func TestTheItemsOfTheFirstVersionAreInitial(t *testing.T) {
	first := modelOf(t, "pmo 2\n\n== old\nkind: feature\n\nstatus: building\n")
	later := modelOf(t, "pmo 2\n\n== old\nkind: feature\n\nstatus: building\n\n== new\nkind: feature\n\nstatus: idea\n")
	w := &walk{times: map[string]*Times{}, last: store.New(), first: true}
	w.step(first, 100)
	w.step(later, 200)
	if old, nw := w.times["old"], w.times["new"]; !old.Initial || old.Added != 100 || nw.Initial || nw.Added != 200 {
		t.Errorf("old %+v, new %+v", old, nw)
	}
	w.forgetAdded()
	if w.times["old"].Initial {
		t.Error("a walk that left the oldest versions out does not know the first one")
	}
	inc := &walk{times: map[string]*Times{}, last: first}
	inc.step(later, 200)
	if inc.times["new"].Initial {
		t.Error("a walk that goes on from a kept past starts after the first version")
	}
}
