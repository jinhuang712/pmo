package store

// The place of an item in the work of a checkpoint. A store of version 1 keeps it on the item, as its field step,
// so an item that two checkpoints deliver has one place for both. A store of version 2 keeps it on the link by
// which the checkpoint delivers the item, so the item has a place in each. Every rule that reads or sets the place
// goes through Step and SetStep, and so works on both.

// Step is the place of item it in the work of checkpoint cp, which delivers it with link l, or "" when it has none.
func (m *Model) Step(cp *Item, l Link, it *Item) string {
	if m.Version < 2 {
		return it.Step
	}
	return cp.LinkValue(l, StepKey)
}

// SetStep gives item it a place in the work of checkpoint cp, which delivers it with link l. An empty step takes the
// place away.
func (m *Model) SetStep(cp *Item, l Link, it *Item, step string) {
	if m.Version < 2 {
		it.Step = step
		return
	}
	cp.SetLinkValue(l, StepKey, step)
}

// Upgrade changes a store of version 1 to version 2: the step of each item moves to every link of type
// DeliveryLink that points at it, also by a former ID, and nothing else changes. It reports whether the store was
// of version 1.
func (m *Model) Upgrade() bool {
	if m.Version >= 2 {
		return false
	}
	r := m.Resolver()
	for _, cp := range m.Items {
		for _, l := range cp.Links {
			id, ok := r.Resolve(l.Target)
			if l.Type != DeliveryLink || !ok || m.Items[id].Step == "" {
				continue
			}
			cp.SetLinkValue(l, StepKey, m.Items[id].Step)
		}
	}
	for _, it := range m.Items {
		it.Step = ""
	}
	m.Version = 2
	return true
}
