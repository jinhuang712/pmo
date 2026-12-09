package history

import (
	"github.com/jinhuang712/pmo/internal/pack"
	"github.com/jinhuang712/pmo/internal/store"
)

// sums are the fingerprints of the items of a packed version, by ID.
type sums map[string]pack.Sum

// parse reads one version of the store. A packed version is read by its fingerprints: an item whose fingerprint is
// the one it had in the version before, last, is that item, and only the others are opened. A version in text form
// is read whole, and has no fingerprints.
func parse(data []byte, last *store.Model, lastSums sums) (*store.Model, sums, error) {
	if !store.IsPacked(data) {
		m, err := store.Parse(data)
		return m, nil, err
	}
	p, err := pack.Read(data)
	if err != nil {
		return nil, nil, err
	}
	m := store.New()
	m.Version, m.Form = store.FormatVersion, store.PackedForm
	now := sums{}
	for _, e := range p.Entries() {
		if e.ID == store.SettingsID {
			continue
		}
		now[e.ID] = e.Sum
		if old, ok := lastSums[e.ID]; ok && old == e.Sum && last != nil && last.Items[e.ID] != nil {
			m.Items[e.ID] = last.Items[e.ID]
			continue
		}
		it, err := openItem(p, e.ID)
		if err != nil {
			return nil, nil, err
		}
		m.Items[e.ID] = it
	}
	return m, now, nil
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
