// Package testutil holds helpers for tests only.
package testutil

const (
	seedMul  = 2685821657736338717
	seedAdd  = 88172645463325252
	shiftA   = 13
	shiftB   = 7
	shiftC   = 17
	dropBits = 33
)

// Rng is a small deterministic generator, so a failing test can be replayed from its seed.
type Rng struct{ s uint64 }

// NewRng returns a generator for the seed.
func NewRng(seed uint64) *Rng { return &Rng{s: seed*seedMul + seedAdd} }

func (r *Rng) next() uint64 {
	r.s ^= r.s << shiftA
	r.s ^= r.s >> shiftB
	r.s ^= r.s << shiftC
	return r.s
}

// Intn returns a number in [0, n).
func (r *Rng) Intn(n int) int { return int(r.next()>>dropBits) % n }
