package views

import (
	"slices"
	"testing"

	"github.com/jinhuang712/pmo/internal/preset"
)

// A dependency can still need attention when all the direct work was done.
// A standing check is owed separately on each target, even with the same ID.
func TestReleaseFactsSeparateCurrentChecksFromPublication(t *testing.T) {
	p := preset.V1
	edition := DeliveryItem{ID: "edition", Status: "verified", Conditions: []Condition{
		{Type: p.ShipLink, ID: "reports", Passed: true, Review: "later verification"},
		{Type: p.WaitLink, ID: "reports", Passed: true, Review: "later verification"},
		{Type: GapEval, ID: "quality", Passed: true, Failed: true},
		{Type: GapTaskset, ID: "audit", Passed: true},
	}}
	other := DeliveryItem{ID: "reports", Conditions: []Condition{
		{Type: GapTaskset, ID: "audit", Why: string(DutyAfterAcceptance)},
		{Type: GapTaskset, ID: "retest", Why: string(DutyHistoryUnavailable)},
		{Type: GapProof},
	}}
	report := Readiness{ID: edition.ID, Ready: true, Delivery: &DeliveryAssessment{
		Items: []DeliveryItem{edition, other, {ID: "cycle", Limits: []string{"dependency cycle"}}},
	}}
	facts := releaseFacts(p, report)
	if facts.Ready || facts.Contents != (Work{Done: 1, Of: 1}) || facts.Checks != (Work{Done: 1, Of: 2}) {
		t.Fatalf("incorrect scope or saved pass: %+v", facts)
	}
	want := []pageGap{
		{On: "edition", ID: "reports", Reason: "review"},
		{On: "edition", ID: "quality", Reason: "failed"},
		{On: "reports", ID: "audit", Reason: "later"},
		{On: "reports", ID: "retest", Reason: "unknown"},
		{On: "reports", Reason: "proof"},
		{On: "cycle", Reason: "unknown"},
	}
	if !slices.Equal(facts.Gaps, want) {
		t.Fatalf("got %+v, want %+v", facts.Gaps, want)
	}
}
