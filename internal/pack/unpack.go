package pack

import (
	"runtime"
	"sync"
)

// unpacked holds the parts of a base once they are unpacked.
type unpacked struct {
	headsDone bool
	allDone   bool
	headsRaw  []byte   // all heads
	lead      []byte   // all heads and then the first segment
	segRaw    [][]byte // each segment
}

// allHeads unpacks the heads of the base once.
func (b *base) allHeads() ([]byte, error) {
	if !b.headsDone {
		raw, err := b.heads.unpack(nil, b.headOff[len(b.ids)], nil)
		if err != nil {
			return nil, err
		}
		b.headsRaw, b.headsDone = raw, true
	}
	return b.headsRaw, nil
}

// segment unpacks segment s once. The first is unpacked right after a copy
// of the heads, which together make the dictionary of the later ones.
func (b *base) segment(s int) ([]byte, error) {
	if b.segRaw[s] != nil {
		return b.segRaw[s], nil
	}
	heads, err := b.allHeads()
	if err != nil {
		return nil, err
	}
	if s > 0 {
		lead, err := b.leadDict()
		if err != nil {
			return nil, err
		}
		b.segRaw[s], err = b.segs[s].unpack(lead, b.segSize[s], nil)
		return b.segRaw[s], err
	}
	if err := b.segs[0].holds(b.segSize[0]); err != nil {
		return nil, err
	}
	lead := append(make([]byte, 0, len(heads)+b.segSize[0]), heads...)
	raw, err := b.segs[0].unpack(heads, b.segSize[0], lead[len(heads):len(heads):cap(lead)])
	if err != nil {
		return nil, err
	}
	b.lead, b.segRaw[0] = lead[:cap(lead)], raw
	return raw, nil
}

// leadDict returns the dictionary of every segment after the first.
func (b *base) leadDict() ([]byte, error) {
	if _, err := b.segment(0); err != nil {
		return nil, err
	}
	return b.lead, nil
}

// own returns the head or the body of item i.
func (b *base) own(i int, h half) ([]byte, error) {
	if h == headHalf {
		all, err := b.allHeads()
		if err != nil {
			return nil, err
		}
		return all[b.headOff[i]:b.headOff[i+1]:b.headOff[i+1]], nil
	}
	if b.bodyLen[i] == 0 {
		return nil, nil
	}
	seg, err := b.segment(b.seg[i])
	if err != nil {
		return nil, err
	}
	end := b.bodyOff[i] + b.bodyLen[i]
	return seg[b.bodyOff[i]:end:end], nil
}

// near returns the text of the base that a head or a body of a change
// entry is packed on: all the heads of the base for a head, and for a body
// the segment that holds the last item of the base whose ID is not after
// id, or the first segment when there is none. Either holds the item's own
// text when the base holds the item.
func (b *base) near(id string, h half) ([]byte, error) {
	if h == headHalf {
		return b.allHeads()
	}
	if len(b.segSize) == 0 {
		return nil, nil
	}
	k := b.place(id)
	if k == len(b.ids) || b.ids[k] != id {
		k--
	}
	s := 0
	if k >= 0 {
		s = min(b.seg[k], len(b.segSize)-1)
	}
	return b.segment(s)
}

// unpackAll unpacks the heads, the first segment, and then every later
// segment of the base at the same time.
func (b *base) unpackAll() error {
	if b.allDone {
		return nil
	}
	if len(b.segs) == 0 {
		_, err := b.allHeads()
		return err
	}
	lead, err := b.leadDict()
	if err != nil {
		return err
	}
	err = parallel(len(b.segs)-1, 1, func(lo, hi int) error {
		for s := lo + 1; s <= hi; s++ {
			if b.segRaw[s] != nil {
				continue
			}
			raw, err := b.segs[s].unpack(lead, b.segSize[s], nil)
			if err != nil {
				return err
			}
			b.segRaw[s] = raw
		}
		return nil
	})
	b.allDone = err == nil
	return err
}

// itemsPerTask is the fewest items a goroutine of Items is given, so that
// a small store is read on one.
const itemsPerTask = 64

// parallel calls do on the ranges of [0, n) on up to as many goroutines as
// there are processors, each range at least least long. It returns the error
// of the first range that failed.
func parallel(n, least int, do func(lo, hi int) error) error {
	tasks := max(1, min(runtime.GOMAXPROCS(0), n/max(least, 1)))
	if tasks == 1 {
		return do(0, n)
	}
	errs := make([]error, tasks)
	var wg sync.WaitGroup
	for t := range tasks {
		wg.Go(func() { errs[t] = do(t*n/tasks, (t+1)*n/tasks) })
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
