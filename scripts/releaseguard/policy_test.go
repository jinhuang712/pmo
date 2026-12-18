package main

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
	"github.com/jinhuang712/pmo/internal/views"
)

func TestLaterDutyNeedsKnownHistoryAndStandingSource(t *testing.T) {
	item := views.DeliveryItem{ID: "old", Status: "verified", AcceptedAt: "before"}
	later := views.Condition{ID: "trial", Type: views.GapTaskset, Source: "standing", Why: "after-acceptance"}
	if !laterDuty(item, later) {
		t.Fatal("a known later requirement should reach candidate review")
	}
	for _, change := range []string{"unknown", "open", "no history", "explicit", "already applied", "failed", "review"} {
		i, c := item, later
		switch change {
		case "unknown":
			c.Unknown = "no history"
		case "open":
			i.Status = "building"
		case "no history":
			i.AcceptedAt = ""
		case "explicit":
			c.Source = "must-pass+standing"
		case "already applied":
			c.Why = "at-acceptance"
		case "failed":
			c.Failed = true
		case "review":
			c.Review = "new inputs"
		}
		var a assessment
		i.Conditions = []views.Condition{c}
		a.inspectItem(1, i, "check")
		if a.downstream != 1 {
			t.Fatalf("%s must block directly", change)
		}
	}
}

func TestReleaseRunAppliesOnlyToItsOwnPendingSuite(t *testing.T) {
	pending := views.Condition{ID: suite, Type: views.GapTaskset, Source: "standing"}
	failed := pending
	failed.Result, failed.Failed = "missed", true
	item := views.DeliveryItem{Conditions: []views.Condition{pending}}
	var a assessment
	a.inspectItem(0, item, "check")
	if !a.clear() {
		t.Fatal("the actual suite on this candidate was ignored")
	}
	a.inspectItem(1, item, "check")
	a.inspectItem(0, item, "rehearse")
	item.Conditions = []views.Condition{failed}
	a.inspectItem(0, item, "check")
	if a.downstream != 1 || len(a.direct) != 2 {
		t.Fatal("a pass escaped its target or replaced a failure")
	}
}

func TestExactReleaseRequired(t *testing.T) {
	root := views.DeliveryItem{ID: "v1-2-30", Kind: "release"}
	report := views.Readiness{ID: root.ID, Delivery: &views.DeliveryAssessment{Items: []views.DeliveryItem{root}}}
	if _, err := assess("v1.2.3", "hash", report, "check"); err == nil {
		t.Fatal("prefix matched")
	}
	report.Delivery.Items[0].Kind = "milestone"
	if _, err := assess("v1.2.30", "hash", report, "check"); err == nil {
		t.Fatal("wrong kind")
	}
}

func TestDefectReviewCannotBeUnlinkedFrom020(t *testing.T) {
	e := engine.New(engine.Options{Dir: t.TempDir()})
	var a assessment
	if err := a.checkDefects(e, views.DeliveryItem{ID: "v0-1-17"}); err != nil || !a.clear() {
		t.Fatalf("unrelated release requested a defect review: %v %+v", err, a)
	}
	if _, err := e.Init(); err != nil {
		t.Fatal(err)
	}
	if err := a.checkDefects(e, views.DeliveryItem{ID: "v0-2-0"}); err != nil || a.clear() {
		t.Fatalf("missing review did not leave a direct gap: %v %+v", err, a)
	}
}
