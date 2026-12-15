package views

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// SortKey is one key of a sort, and whether it sorts from the highest value down.
type SortKey struct {
	Key  RowKey
	Desc bool
}

// ParseSort reads the keys of --sort: each a key, with a - before it to sort that key from the highest value down.
func ParseSort(words []string) ([]SortKey, error) {
	out := make([]SortKey, 0, len(words))
	for _, w := range words {
		name, desc := strings.CutPrefix(w, "-")
		k, err := keyNamed("--sort", name)
		if err != nil {
			return nil, err
		}
		out = append(out, SortKey{Key: k, Desc: desc})
	}
	return out, nil
}

// keyNamed finds a key that a flag names, and fails with the names of every key when there is none.
func keyNamed(flag, name string) (RowKey, error) {
	k, ok := RowKeyOf(name)
	if !ok && flag == "--sort" && name == SortCount {
		return RowKey{}, fmt.Errorf("--sort: %s is no key of a row: it orders the groups of --by by their number of items, "+
			"as in pmo list --by tag --count --sort -%s", SortCount, SortCount)
	}
	if !ok {
		return RowKey{}, fmt.Errorf("%s: no row has the key %q; the keys are %s", flag, name, strings.Join(KeyNames(), ", "))
	}
	return k, nil
}

// SortFacts are the derived facts that the keys of a sort read.
func SortFacts(keys []SortKey) []string {
	var out []string
	for _, k := range keys {
		if k.Key.Fact {
			out = append(out, k.Key.Name)
		}
	}
	return out
}

// CompareRows compares two rows by the keys in turn. A row that lacks a value of a key comes after one that has it,
// whichever way the key sorts. Rows equal on every key compare equal, so that a stable sort keeps their order.
func CompareRows(p *preset.Preset, keys []SortKey, a, b index.Row) int {
	for _, k := range keys {
		va, vb := k.Key.Counts(p, a), k.Key.Counts(p, b)
		if (len(va) == 0) != (len(vb) == 0) {
			if len(va) == 0 {
				return 1
			}
			return -1
		}
		c := k.Key.compareValues(p, va, vb)
		if k.Desc {
			c = -c
		}
		if c != 0 {
			return c
		}
	}
	return 0
}

// SortRows sorts rows by the keys, and keeps the order of rows that are equal on every key.
func SortRows(p *preset.Preset, keys []SortKey, rows []index.Row) {
	SortBy(p, keys, rows, func(r index.Row) index.Row { return r })
}

// SortBy sorts anything that holds a row by the keys of its row, and keeps the order of those equal on every key.
func SortBy[T any](p *preset.Preset, keys []SortKey, s []T, row func(T) index.Row) {
	if len(keys) == 0 {
		return
	}
	slices.SortStableFunc(s, func(a, b T) int { return CompareRows(p, keys, row(a), row(b)) })
}
