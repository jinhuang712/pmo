package cli

import (
	"slices"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

// The keys of a result join without repeats, a write adds the keys of the links it keeps, breaks and loses, and a write
// whose value is a list adds result once, under which the list stands when links come with it.
func TestTheKeysOfAResultComeFromItsType(t *testing.T) {
	if got := unionKeys([]string{"a", "b"}, []string{"b", "c"}); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("unionKeys = %v", got)
	}
	if got := writeTypeKeys[removedJSON](); !slices.Equal(got, []string{"removed", "title", "kept_links", "broken_links", "lost_links"}) {
		t.Errorf("writeTypeKeys[removedJSON] = %v", got)
	}
	keys := writeTypeKeys[[]engine.Row]()
	if n := len(slices.DeleteFunc(slices.Clone(keys), func(k string) bool { return k != "result" })); n != 1 {
		t.Errorf("result comes %d times in %v", n, keys)
	}
	if got := (&call{name: "plan"}).writeKeys([]engine.Row{}); !slices.Equal(got, keys) {
		t.Errorf("writeKeys of a list = %v, help says %v", got, keys)
	}
}
