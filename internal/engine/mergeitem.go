package engine

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// MergeItem merges From into Into, moving its children, links, tags, files, body and references onto Into, keeping
// From's ID in Into's former IDs, and deleting From.
type MergeItem struct {
	From, Into string
}

// Merged names the two items combined by MergeItem.
type Merged struct{ From, Into, Title string }

func (mi MergeItem) guarded() bool { return true }

func (mi MergeItem) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	if mi.Into == "" {
		return nil, fail("merge requires --into <id>")
	}
	fromID, err := x.Resolve(mi.From)
	if err != nil {
		return nil, fail("%w", err)
	}
	intoID, err := x.Resolve(mi.Into)
	if err != nil {
		return nil, fail("%w", err)
	}
	if fromID == intoID {
		return nil, fail("cannot merge %s into itself", fromID)
	}
	if isUnder(m, intoID, fromID) {
		return nil, fail("%s cannot merge into %s, which sits under it", fromID, intoID)
	}
	bodyShift := 0
	if intoBody := m.Items[intoID].Body; intoBody != "" && m.Items[fromID].Body != "" {
		bodyShift = len(intoBody) + len("\n\n")
	}
	if err := mergeItems(m, fromID, intoID); err != nil {
		return nil, err
	}
	s.checkOwnership = true
	s.follow(fromID, intoID, bodyShift)
	return func(after *index.Index) (any, error) {
		r, err := rowOf(after, intoID)
		if err != nil {
			return nil, err
		}
		return Merged{From: fromID, Into: r.ID, Title: r.Title}, nil
	}, nil
}

func mergeItems(m *store.Model, fromID, intoID string) error {
	from, into := m.Items[fromID], m.Items[intoID]
	if err := reparentChildren(m, fromID, intoID); err != nil {
		return err
	}
	mergeItemFields(into, from, m.Version)
	mergeOutgoingLinks(into, from)
	dropShadowedLinkValues(m, fromID, intoID)
	delete(m.Items, fromID)
	m.Rewrite(func(ptr string) string {
		if ptr == fromID {
			return intoID
		}
		return ptr
	})
	cleanAllLinks(m)
	return nil
}

func reparentChildren(m *store.Model, fromID, intoID string) error {
	for _, ch := range siblingsOf(m, fromID, "") {
		r, err := rankFor(m, intoID, ch.ID, placement{mode: "last"})
		if err != nil {
			return err
		}
		ch.Parent, ch.Rank = intoID, r
	}
	return nil
}

func mergeItemFields(into, from *store.Item, version int) {
	into.Tags = appendUnique(into.Tags, from.Tags)
	slices.Sort(into.Tags)
	into.Scopes = appendUnique(into.Scopes, from.Scopes)
	slices.Sort(into.Scopes)
	into.On = appendUnique(into.On, from.On)
	slices.Sort(into.On)
	into.Files = appendUnique(into.Files, from.Files)
	for _, file := range from.Files {
		if role := from.FileRole(file); role != "" && into.FileRole(file) == "" {
			into.SetFileRole(file, role)
		}
	}
	into.Body = joinBodies(into.Body, from.Body)
	appendWas(into, from.ID, from.Was)
	if from.Note != "" {
		if into.Note == "" {
			into.Note = from.Note
		} else if into.Note != from.Note {
			into.Note += "; " + from.Note
		}
	}
	if version < store.FormatVersion && into.Step == "" && from.Step != "" {
		into.Step = from.Step
	}
}

func appendUnique(dst, add []string) []string {
	for _, s := range add {
		if !slices.Contains(dst, s) {
			dst = append(dst, s)
		}
	}
	return dst
}

func joinBodies(intoBody, fromBody string) string {
	switch {
	case fromBody == "":
		return intoBody
	case intoBody == "":
		return fromBody
	default:
		return intoBody + "\n\n" + fromBody
	}
}

func appendWas(into *store.Item, fromID string, fromWas []string) {
	for _, w := range append([]string{fromID}, fromWas...) {
		if w != into.ID && !slices.Contains(into.Was, w) {
			into.Was = append(into.Was, w)
		}
	}
}

func mergeOutgoingLinks(into, from *store.Item) {
	for _, l := range from.Links {
		if l.Target == into.ID {
			continue
		}
		into.AddLink(l)
		mergeLinkValues(into, l, from.LinkValues[l])
	}
}

func mergeLinkValues(into *store.Item, l store.Link, kvs []store.KV) {
	for _, kv := range kvs {
		if hasKV(into.LinkValues[l], kv.Key) {
			continue
		}
		if into.LinkValues == nil {
			into.LinkValues = map[store.Link][]store.KV{}
		}
		into.LinkValues[l] = append(into.LinkValues[l], kv)
	}
}

func hasKV(kvs []store.KV, key string) bool {
	return slices.ContainsFunc(kvs, func(kv store.KV) bool { return kv.Key == key })
}

// dropShadowedLinkValues removes LinkValues targeting fromID when an item already has the same link to intoID,
// so m.Rewrite never overwrites intoID's values in map-iteration order.
func dropShadowedLinkValues(m *store.Model, fromID, intoID string) {
	for _, it := range m.Items {
		for _, l := range it.Links {
			if l.Target == fromID && it.HasLink(store.Link{Type: l.Type, Target: intoID}) {
				delete(it.LinkValues, l)
			}
		}
	}
}

func cleanAllLinks(m *store.Model) {
	for _, it := range m.Items {
		dedupItemLinks(it)
	}
}

func dedupItemLinks(it *store.Item) {
	var clean []store.Link
	seen := map[store.Link]bool{}
	for _, l := range it.Links {
		if l.Target == it.ID || seen[l] {
			continue
		}
		seen[l] = true
		clean = append(clean, l)
	}
	it.Links = clean
	for l := range it.LinkValues {
		if !seen[l] {
			delete(it.LinkValues, l)
		}
	}
}
