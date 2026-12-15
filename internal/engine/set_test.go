package engine_test

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

type reopenProofCase struct {
	id, start, next, supplied, wantProof, reopened string
	hold                                           bool
}

func TestSetProofAfterReopeningVerifiedWork(t *testing.T) {
	for _, form := range []string{"text", "packed"} {
		t.Run(form, func(t *testing.T) {
			e, _ := newProject(t)
			if form == "packed" {
				if _, err := e.Upgrade(); err != nil {
					t.Fatal(err)
				}
			}
			for _, tc := range []reopenProofCase{
				{id: "direct", start: "verified", next: "building", reopened: "verified"},
				{id: "resume", start: "verified", next: "building", hold: true, reopened: "verified"},
				{id: "new-proof", start: "verified", next: "building", hold: true, supplied: "Nightly run", wantProof: "Nightly run", reopened: "verified"},
				{id: "same-proof", start: "verified", next: "building", hold: true, supplied: "Smoke run", wantProof: "Smoke run", reopened: "verified"},
				{id: "return", start: "verified", next: "verified", hold: true, wantProof: "Smoke run"},
				{id: "claimed", start: "claimed", next: "building", hold: true, wantProof: "Smoke run", reopened: "claimed"},
			} {
				t.Run(tc.id, func(t *testing.T) {
					runReopenProofCase(t, e, tc)
				})
			}
		})
	}
}

func runReopenProofCase(t *testing.T, e *engine.Engine, tc reopenProofCase) {
	t.Helper()
	do[engine.Row](t, e, engine.Add{ID: tc.id, Kind: "feature", Title: tc.id, Status: tc.start, Proof: "Smoke run"})
	if tc.hold {
		row := do[engine.Row](t, e, engine.Set{Ref: tc.id, Fields: []engine.Field{{Name: "status", Value: "on-hold"}}})
		if row.Status != "on-hold" || row.From != tc.start || row.Proof != "Smoke run" {
			t.Fatalf("put on hold: status=%q from=%q proof=%q", row.Status, row.From, row.Proof)
		}
	}
	fields := []engine.Field{{Name: "status", Value: tc.next}}
	if tc.supplied != "" {
		fields = append(fields, engine.Field{Name: "proof", Value: tc.supplied})
	}
	applied, err := e.Do(engine.Set{Ref: tc.id, Fields: fields})
	if err != nil {
		t.Fatal(err)
	}
	row, ok := applied.Results[0].(engine.Row)
	if !ok {
		t.Fatalf("unexpected result type %T", applied.Results[0])
	}
	if row.Status != tc.next || row.From != "" || row.Proof != tc.wantProof || applied.Reopened[tc.id] != tc.reopened {
		t.Errorf("status=%q from=%q proof=%q reopened=%q, want status=%q from empty proof=%q reopened=%q",
			row.Status, row.From, row.Proof, applied.Reopened[tc.id], tc.next, tc.wantProof, tc.reopened)
	}
	if tc.id == "resume" {
		readiness, err := e.Ready([]string{tc.id})
		if err != nil || len(readiness) != 1 || readiness[0].Ready || len(readiness[0].Gaps) != 1 || readiness[0].Gaps[0].Gap != engine.GapProof {
			t.Errorf("readiness after resume: %+v, %v", readiness, err)
		}
	}
}
