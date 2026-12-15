package history

// HoldProofUnchanged reports whether an item returning at toIdx from a side status left at fromIdx
// kept its pre-hold proof and must-pass acceptance links intact across the entire hold interval.
func HoldProofUnchanged(t *Times, fromIdx, toIdx int) bool {
	if t == nil || fromIdx < 0 || toIdx <= fromIdx+1 || toIdx >= len(t.Moves) {
		return false
	}
	if t.Moves[fromIdx].Unresolved || t.Moves[toIdx].Unresolved || t.Moves[toIdx].ClearedResult {
		return false
	}
	want := proofBeforeHold(t, fromIdx)
	if t.Moves[toIdx].Proof != want {
		return false
	}
	for k := fromIdx + 1; k < toIdx; k++ {
		m := t.Moves[k]
		if m.Proof != want || m.Unresolved || m.ClearedResult {
			return false
		}
	}
	return !proofChangedInHold(t, fromIdx, toIdx, want)
}

func proofBeforeHold(t *Times, j int) string {
	proof := t.Moves[j].Proof
	for _, pm := range t.ProofMoves {
		if moveAfter(pm, t.Moves[j]) && moveAfter(t.Moves[j+1], pm) {
			proof = pm.Proof
		}
	}
	return proof
}

func proofChangedInHold(t *Times, fromIdx, toIdx int, want string) bool {
	for _, pm := range t.ProofMoves {
		if moveAfter(pm, t.Moves[fromIdx+1]) && moveAfter(t.Moves[toIdx], pm) {
			if pm.Proof != want || pm.ClearedResult {
				return true
			}
		}
	}
	return false
}

func moveAfter(a, b Move) bool {
	if a.Step > 0 || b.Step > 0 {
		return a.Step > b.Step
	}
	return a.At > b.At
}
