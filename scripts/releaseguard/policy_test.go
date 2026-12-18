package main

import (
	"slices"
	"strings"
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
		a.inspectItem("v0-2-0", 1, i, "check")
		if a.downstream != 1 {
			t.Fatalf("%s must block directly", change)
		}
	}
}

func assessReview(t *testing.T, tag string, items ...views.DeliveryItem) assessment {
	t.Helper()
	root := views.DeliveryItem{
		ID: strings.ReplaceAll(tag, ".", "-"), Kind: "release", Status: "agreed",
		Conditions: []views.Condition{
			{Type: "ships", Passed: true},
			{Type: views.GapTaskset, ID: docs, Source: "must-pass", Result: "met", Passed: true},
			{Type: views.GapTaskset, ID: suite, Source: "standing"},
		},
	}
	report := views.Readiness{
		ID:       root.ID,
		Delivery: &views.DeliveryAssessment{Items: append([]views.DeliveryItem{root}, items...)},
	}
	a, err := assess(tag, "candidate", report, "check")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func assertReviewAuthorization(t *testing.T, a assessment, check string, targets []string) {
	t.Helper()
	got := approval{Tag: a.application.Tag, Commit: "candidate", Approved: true, Coverage: make(map[string]coverage)}
	for _, invalid := range []coverage{
		{Targets: targets[:len(targets)-1], Proof: "candidate run", Reviewed: true},
		{Targets: []string{"other"}, Proof: "candidate run", Reviewed: true},
		{Targets: append(slices.Clone(targets), "other"), Proof: "candidate run", Reviewed: true},
		{Targets: targets, Reviewed: true},
		{Targets: targets, Proof: "candidate run"},
	} {
		got.Coverage[check] = invalid
		if err := a.authorize(got); err == nil {
			t.Errorf("incomplete or inexact coverage authorized: %+v", invalid)
		}
	}
	got.Coverage[check] = coverage{Targets: targets, Proof: "candidate run", Reviewed: true}
	if err := a.authorize(got); err != nil {
		t.Fatal(err)
	}
}

func TestDeferredSpeedCheckRequires020VerifiedMetAcceptance(t *testing.T) {
	item := views.DeliveryItem{ID: "second", Status: "verified", AcceptedAt: "before"}
	speed := views.Condition{
		Type: views.GapEval, ID: "eval-check-suite-speed", Passed: true, Failed: true,
		Evidence: &views.EvalEvidence{Available: true, Accepted: &views.EvalObs{Result: "met"}},
	}
	item.Conditions = []views.Condition{speed}
	unpassed := item
	unpassed.ID = "first"
	unpassed.Conditions = []views.Condition{speed}
	unpassed.Conditions[0].Passed = false
	targets := []string{"first", "second"}
	for _, tag := range []string{"v0.2.0", "v0.2.1"} {
		a := assessReview(t, tag, item, unpassed)
		if got := a.application.Coverage[speed.ID].Targets; !slices.Equal(got, targets) {
			t.Fatalf("%s speed review targets = %v, want %v", tag, got, targets)
		}
		assertReviewAuthorization(t, a, speed.ID, targets)
	}

	for _, tc := range []struct {
		name   string
		change func(*string, *views.DeliveryItem, *views.Condition)
	}{
		{"different release", func(id *string, _ *views.DeliveryItem, _ *views.Condition) { *id = "v0-2-2" }},
		{"open item", func(_ *string, i *views.DeliveryItem, _ *views.Condition) { i.Status = "building" }},
		{"missing acceptance date", func(_ *string, i *views.DeliveryItem, _ *views.Condition) { i.AcceptedAt = "" }},
		{"different type", func(_ *string, _ *views.DeliveryItem, c *views.Condition) { c.Type = views.GapTaskset }},
		{"different eval", func(_ *string, _ *views.DeliveryItem, c *views.Condition) { c.ID = "other" }},
		{"missing evidence", func(_ *string, _ *views.DeliveryItem, c *views.Condition) { c.Evidence = nil }},
		{"unavailable evidence", func(_ *string, _ *views.DeliveryItem, c *views.Condition) { c.Evidence.Available = false }},
		{"missing accepted observation", func(_ *string, _ *views.DeliveryItem, c *views.Condition) { c.Evidence.Accepted = nil }},
		{"missed at acceptance", func(_ *string, _ *views.DeliveryItem, c *views.Condition) { c.Evidence.Accepted.Result = "missed" }},
		{"no failure", func(_ *string, _ *views.DeliveryItem, c *views.Condition) { c.Failed = false }},
		{"unknown history", func(_ *string, _ *views.DeliveryItem, c *views.Condition) { c.Unknown = "no history" }},
		{"other review", func(_ *string, _ *views.DeliveryItem, c *views.Condition) { c.Review = "new inputs" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, i, c := "v0-2-0", item, speed
			ev, accepted := *speed.Evidence, *speed.Evidence.Accepted
			ev.Accepted, c.Evidence = &accepted, &ev
			tc.change(&id, &i, &c)
			if deferredSpeedCheck(id, i, c) {
				t.Fatal("condition qualified for deferred speed review")
			}
		})
	}
}

func TestHistoricalPlaceOrderReviewRequiresVerifiedPlaceWait(t *testing.T) {
	item := views.DeliveryItem{ID: "engine-works", Status: "verified", AcceptedAt: "before"}
	wait := views.Condition{
		Type: "waits-for", ID: "mvp", Why: "place", Passed: true,
		Review: "dependent proof predates or excludes this verification",
	}
	item.Conditions = []views.Condition{wait}
	a := assessReview(t, "v0.2.0", item)
	const check = "waits-for:mvp"
	targets := []string{item.ID}
	if got := a.application.Coverage[check].Targets; !slices.Equal(got, targets) {
		t.Fatalf("place wait review targets = %v, want %v", got, targets)
	}

	for _, tc := range []struct {
		name   string
		change func(*views.DeliveryItem, *views.Condition)
	}{
		{"explicit wait", func(_ *views.DeliveryItem, c *views.Condition) { c.Why = "" }},
		{"open item", func(i *views.DeliveryItem, _ *views.Condition) { i.Status = "building" }},
		{"missing acceptance date", func(i *views.DeliveryItem, _ *views.Condition) { i.AcceptedAt = "" }},
		{"different type", func(_ *views.DeliveryItem, c *views.Condition) { c.Type = "ships" }},
		{"unpassed wait", func(_ *views.DeliveryItem, c *views.Condition) { c.Passed = false }},
		{"failed wait", func(_ *views.DeliveryItem, c *views.Condition) { c.Failed = true }},
		{"unknown history", func(_ *views.DeliveryItem, c *views.Condition) { c.Unknown = "no history" }},
		{"different review", func(_ *views.DeliveryItem, c *views.Condition) { c.Review = "new inputs" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			i, c := item, wait
			tc.change(&i, &c)
			if historicalPlaceOrderReview(i, c) {
				t.Fatal("condition qualified for historical place review")
			}
		})
	}

	assertReviewAuthorization(t, a, check, targets)
}

func TestReleaseRunAppliesOnlyToItsOwnPendingSuite(t *testing.T) {
	pending := views.Condition{ID: suite, Type: views.GapTaskset, Source: "standing"}
	failed := pending
	failed.Result, failed.Failed = "missed", true
	item := views.DeliveryItem{Conditions: []views.Condition{pending}}
	var a assessment
	a.inspectItem("v0-2-0", 0, item, "check")
	if !a.clear() {
		t.Fatal("the actual suite on this candidate was ignored")
	}
	a.inspectItem("v0-2-0", 1, item, "check")
	a.inspectItem("v0-2-0", 0, item, "rehearse")
	item.Conditions = []views.Condition{failed}
	a.inspectItem("v0-2-0", 0, item, "check")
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
