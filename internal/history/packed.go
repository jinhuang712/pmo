package history

import (
	"github.com/jinhuang712/pmo/internal/pack"
	"github.com/jinhuang712/pmo/internal/store"
)

// parse reads one version of the store after another. last is the version before with its packed file, or nil for
// none. A packed version is read by its fingerprints: an item whose fingerprint is the one it had in the version
// before is that item, and only the others are opened, on the base that both versions mostly share. A version in text
// form is read whole, and has no packed file.
func parse(data []byte, last *store.Model, lastFile *pack.Pack) (*store.Model, *pack.Pack, error) {
	if !store.IsPacked(data) {
		m, err := store.Parse(data)
		return m, nil, err
	}
	p, err := pack.ReadAfter(lastFile, data)
	if err != nil {
		return nil, nil, err
	}
	m := store.New()
	m.Version, m.Form = store.FormatVersion, store.PackedForm
	for _, e := range p.Entries() {
		if e.ID == store.SettingsID {
			continue
		}
		it := sameItem(last, lastFile, e)
		if it == nil {
			if it, err = openItem(p, e.ID); err != nil {
				return nil, nil, err
			}
		}
		m.Items[e.ID] = it
	}
	return m, p, nil
}

// sameItem gives the item of the version before when its fingerprint is the one of e, and nil otherwise.
func sameItem(last *store.Model, lastFile *pack.Pack, e pack.Entry) *store.Item {
	if last == nil || lastFile == nil {
		return nil
	}
	if sum, ok := lastFile.Sum(e.ID); !ok || sum != e.Sum {
		return nil
	}
	return last.Items[e.ID]
}

// openItem unpacks one item of a packed version.
func openItem(p *pack.Pack, id string) (*store.Item, error) {
	pi, _, err := p.Item(id)
	if err != nil {
		return nil, err
	}
	it, err := store.ItemOfHead(pi.ID, pi.Head)
	if err != nil {
		return nil, err
	}
	it.Body = string(pi.Body)
	return it, nil
}
