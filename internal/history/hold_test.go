package history

import "testing"

func holdTestBase() *Times {
	return &Times{Moves: []Move{
		{Status: "verified", Proof: "T1", At: 10, Step: 1},
		{Status: "on-hold", From: "verified", Proof: "T1", At: 20, Step: 2},
		{Status: "verified", Proof: "T1", At: 30, Step: 3},
	}}
}

func TestHoldProofUnchanged(t *testing.T) {
	t.Parallel()
	if HoldProofUnchanged(nil, 0, 2) {
		t.Fatal("nil times should return false")
	}
	outOfBounds := holdTestBase()
	if !HoldProofUnchanged(outOfBounds, 0, 2) {
		t.Error("intact hold should return true")
	}
	if HoldProofUnchanged(outOfBounds, -1, 2) || HoldProofUnchanged(outOfBounds, 0, 1) || HoldProofUnchanged(outOfBounds, 0, 3) {
		t.Error("out-of-bounds indices should return false")
	}

	editedPreHold := holdTestBase()
	editedPreHold.Moves[0].Proof = "T1-orig"
	editedPreHold.ProofMoves = []Move{{Status: "on-hold", Proof: "T1", At: 15, Step: 2}}
	editedPreHold.Moves[1].Step, editedPreHold.Moves[2].Step = 3, 4
	if !HoldProofUnchanged(editedPreHold, 0, 2) {
		t.Error("pre-hold proof wording edit matching resumed proof should stay intact")
	}

	midChanged := holdTestBase()
	midChanged.ProofMoves = []Move{{Status: "on-hold", Proof: "T2", At: 25, Step: 3}}
	midChanged.Moves[2].Step = 4
	if HoldProofUnchanged(midChanged, 0, 2) {
		t.Error("mid-hold proof change should return false")
	}
}

func TestHoldProofUnchangedRejectsClearedAndUnresolved(t *testing.T) {
	t.Parallel()
	for name, mutate := range map[string]func(*Times){
		"cleared-on-resume": func(ts *Times) { ts.Moves[2].ClearedResult = true },
		"cleared-mid-hold": func(ts *Times) {
			ts.ProofMoves = []Move{{Status: "on-hold", Proof: "T1", At: 25, Step: 3, ClearedResult: true}}
			ts.Moves[2].Step = 4
		},
		"unresolved-start": func(ts *Times) { ts.Moves[0].Unresolved = true },
		"unresolved-mid": func(ts *Times) {
			ts.Moves = append(ts.Moves[:2], Move{Status: "halted", Proof: "T1", Step: 3, Unresolved: true}, ts.Moves[2])
			ts.Moves[3].Step = 4
		},
		"unresolved-end": func(ts *Times) { ts.Moves[2].Unresolved = true },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ts := holdTestBase()
			mutate(ts)
			if HoldProofUnchanged(ts, 0, len(ts.Moves)-1) {
				t.Errorf("%s: expected false", name)
			}
		})
	}
}
