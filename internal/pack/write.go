package pack

import (
	"bytes"
	"errors"
	"math"
)

// RebaseShare is the share of the base, in percent, that the changes may
// reach before a new base is written. A low share keeps the file small, and
// costs git a whole new base more often. TestRebaseShares replays real
// histories to choose it; with MinBase at 8 KB it measured on 2026-12-09:
//
//	pmo's own 91 versions, 9 KB to 181 KB of text:
//	share  bases  largest file  last file  git before gc  git after gc
//	 20%    13       41.1%        32.0%       0.90 x         3.35 x
//	 40%     8       41.1%        32.3%       0.91 x         2.57 x
//	 80%     4       66.0%        35.8%       0.95 x         1.92 x
//	100%     4       66.0%        34.2%       0.95 x         1.95 x
//	150%     4       66.0%        31.0%       0.99 x         2.20 x
//	200%     3       66.0%        38.6%       1.00 x         2.11 x
//	400%     2       66.0%        44.2%       1.11 x         1.91 x
//	never    1       66.0%        54.5%       1.34 x         2.08 x
//
//	a real store of 19 versions, 790 KB to 805 KB of text: one base at
//	every share from 20% up, 29.6% of the text, 0.78 x and 1.03 x.
//
// The sizes are of the file against the text of its items, and git's are
// against the same history kept as text. A store that is still growing costs
// git about twice its text after a gc at any share: a new base is packed
// anew, and so is each change to an item that the base does not hold, and
// git can keep neither as a small difference. 100% gives close to the least
// for git, with the last file near a third of its text; the largest file,
// 66%, is of a store of a few KB.
const RebaseShare = 100

// MinBase is the size, in bytes, that a base counts as when it is smaller,
// so a tiny store does not write a new base on every change.
const MinBase = 8 << 10

// A replay can try a different rule without changing other writers.
type baseRule struct {
	share, minBytes int
}

// Write returns the bytes of a file that holds items, written on prev. The
// order of items does not matter, and no ID may be given twice.
//
// With a nil prev, or when the changes over the base of prev would pass the
// share that RebaseShare names, the file has a new base and no changes.
// Otherwise it keeps the base of prev byte for byte, and every change entry
// of prev whose item has not changed since, and packs only the rest.
func Write(prev *Pack, items []Item) ([]byte, error) {
	return baseRule{RebaseShare, MinBase}.write(prev, items)
}

func (rule baseRule) write(prev *Pack, items []Item) ([]byte, error) {
	sorted, err := sortItems(items)
	if err != nil {
		return nil, err
	}
	sums := make([]Sum, len(sorted))
	for i, it := range sorted {
		sums[i] = Fingerprint(it)
	}
	if prev == nil {
		return writeBase(sorted, sums)
	}
	changes, err := diff(prev, sorted, sums)
	if err != nil {
		return nil, err
	}
	part := appendChanges(nil, changes)
	if rule.needsNewBase(len(prev.base.raw), len(part)) {
		return writeBase(sorted, sums)
	}
	return assemble(prev.base.raw, part)
}

// needsNewBase says whether changes of this size call for a new base.
func (rule baseRule) needsNewBase(baseLen, changesLen int) bool {
	return changesLen*100 > max(baseLen, rule.minBytes)*rule.share
}

func writeBase(items []Item, sums []Sum) ([]byte, error) {
	return assemble(appendBase(nil, items, sums), appendChanges(nil, nil))
}

func assemble(base, changes []byte) ([]byte, error) {
	baseLen, ok1 := lenU32(base)
	changesLen, ok2 := lenU32(changes)
	if !ok1 || !ok2 {
		return nil, errors.New("pack: the store is too large")
	}
	out := make([]byte, 0, headerSize+len(base)+len(changes))
	out = appendHeader(out, baseLen, changesLen)
	return append(append(out, base...), changes...), nil
}

// differ makes the change entries of a new version over the base of prev.
type differ struct {
	b   *base
	old map[string]*change // the entries of prev that put an item
	out []change
	i   int // the next place of the base to take
}

// diff gives the change entries of items, in ID order, over the base of
// prev. An entry of prev whose item has the same fingerprint is taken as it
// is.
func diff(prev *Pack, items []Item, sums []Sum) ([]change, error) {
	d := differ{b: prev.base, old: make(map[string]*change, len(prev.changes))}
	for i := range prev.changes {
		if ch := &prev.changes[i]; ch.op != opRemoved {
			d.old[ch.id] = ch
		}
	}
	for k, it := range items {
		if err := d.put(it, sums[k]); err != nil {
			return nil, err
		}
	}
	d.removeUntil(len(d.b.ids))
	return d.out, nil
}

// removeUntil marks the items of the base before place end as removed.
func (d *differ) removeUntil(end int) {
	for ; d.i < end; d.i++ {
		d.out = append(d.out, change{id: d.b.ids[d.i], op: opRemoved, at: d.i})
	}
}

// put gives the entry of one item, if it needs one.
func (d *differ) put(it Item, sum Sum) error {
	k := d.b.place(it.ID)
	d.removeUntil(k)
	at := -1
	if k < len(d.b.ids) && d.b.ids[k] == it.ID {
		at, d.i = k, k+1
		if d.b.sums[at] == sum {
			return nil
		}
	}
	if ch := d.old[it.ID]; ch != nil && ch.sum == sum {
		d.out = append(d.out, *ch)
		return nil
	}
	ch, err := packChange(d.b, it, sum, at)
	d.out = append(d.out, ch)
	return err
}

// packChange packs the item it, which stands at place at in the base, or
// at -1 when the base does not hold it.
func packChange(b *base, it Item, sum Sum, at int) (change, error) {
	ch := change{id: it.ID, op: opChanged, at: at, sum: sum}
	if at < 0 {
		ch.op = opAdded
	}
	var err error
	if ch.head, err = packPiece(b, it.ID, it.Head, at, headHalf); err != nil {
		return ch, err
	}
	ch.body, err = packPiece(b, it.ID, it.Body, at, bodyHalf)
	return ch, err
}

// packPiece packs a head or a body in every mode that fits, and keeps the
// smallest. A tie goes to the lower mode, so the choice is the same each
// time.
//
// The text of the base near an item packs it far better than nothing, and
// better than the item's own text alone. Measured on 2026-12-09 by replaying
// a real store of 19 versions on one base, summed over the change entries of
// every version:
//
//	                 no dictionary  own text  near (as written)
//	added heads         37.1 KB        -         15.0 KB
//	added bodies       123.5 KB        -         76.2 KB
//	changed heads          -         37.1 KB     29.4 KB
//	changed bodies         -        291.0 KB    195.7 KB
func packPiece(b *base, id string, text []byte, at int, h half) (piece, error) {
	if at >= 0 {
		own, err := b.own(at, h)
		if err != nil {
			return piece{}, err
		}
		if bytes.Equal(own, text) {
			return piece{mode: modeSame, size: len(text)}, nil
		}
	}
	best := piece{mode: modeRaw, size: len(text), data: text}
	try := func(mode byte, dict []byte) {
		if data := compress(text, dict, entryLevel); len(data) < len(best.data) {
			best = piece{mode: mode, size: len(text), data: data}
		}
	}
	try(modePlain, nil)
	near, err := b.near(id, h)
	if err != nil {
		return best, err
	}
	if len(near) > 0 {
		try(modeNear, near)
	}
	return best, nil
}

// lenU32 returns the length of b, and false when it does not fit in 4 bytes.
func lenU32(b []byte) (uint32, bool) {
	n := len(b)
	if n < 0 || n > math.MaxUint32 {
		return 0, false
	}
	return uint32(n), true
}
