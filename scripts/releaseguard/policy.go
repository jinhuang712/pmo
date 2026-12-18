// Package main checks the release policy of this repository. The general
// delivery assessment always keeps all unmet requirements, including later ones.
package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/views"
)

const (
	suite = "repo-seven-checks"
	docs  = "stage-readme-doc-alignment"
)

// An approval is supplied from outside the candidate. Each coverage entry
// needs proof and an explicit review of exactly the affected targets.
type approval struct {
	Tag      string              `json:"tag"`
	Commit   string              `json:"commit"`
	Approved bool                `json:"approved"`
	Coverage map[string]coverage `json:"coverage"`
}

type coverage struct {
	Targets  []string `json:"targets"`
	Proof    string   `json:"proof"`
	Reviewed bool     `json:"reviewed"`
}

type assessment struct {
	application approval
	direct      []string
	downstream  int
}

func (a *assessment) requireReview(check, target string) {
	c := a.application.Coverage[check]
	c.Targets = append(c.Targets, target)
	a.application.Coverage[check] = c
}

func (a *assessment) authorize(got approval) error {
	want := a.application
	if got.Tag != want.Tag || got.Commit != want.Commit || !got.Approved {
		return fmt.Errorf("missing owner authorization for %s at %s", want.Tag, want.Commit)
	}
	if len(a.direct) != 0 || a.downstream != 0 {
		return fmt.Errorf("delivery conditions remain open for %s", want.Tag)
	}
	if len(got.Coverage) != len(want.Coverage) {
		return fmt.Errorf("reviewed coverage differs from the candidate")
	}
	for check, expected := range want.Coverage {
		c := got.Coverage[check]
		slices.Sort(c.Targets)
		if !c.Reviewed || strings.TrimSpace(c.Proof) == "" || !slices.Equal(expected.Targets, c.Targets) {
			return fmt.Errorf("candidate proof or exact coverage review missing for %s", check)
		}
	}
	return nil
}

func laterDuty(item views.DeliveryItem, c views.Condition) bool {
	return item.Status == "verified" && item.AcceptedAt != "" && c.Type == views.GapTaskset &&
		c.Source == "standing" && c.Why == string(views.DutyAfterAcceptance) && !c.Passed &&
		c.Result == "" && !c.Failed && c.Unknown == "" && c.Review == ""
}

func deferredSpeedCheck(rootID string, item views.DeliveryItem, c views.Condition) bool {
	return (rootID == "v0-2-0" || rootID == "v0-2-1") && item.Status == "verified" && item.AcceptedAt != "" &&
		c.Type == views.GapEval && c.ID == "eval-check-suite-speed" &&
		c.Evidence != nil && c.Evidence.Available && c.Evidence.Accepted != nil && c.Evidence.Accepted.Result == "met" &&
		c.Failed && c.Unknown == "" && c.Review == ""
}

func historicalPlaceOrderReview(item views.DeliveryItem, c views.Condition) bool {
	return item.Status == "verified" && item.AcceptedAt != "" && c.Type == "waits-for" && c.Why == "place" &&
		c.Passed && !c.Failed && c.Unknown == "" && c.Review == "dependent proof predates or excludes this verification"
}

func (a assessment) clear() bool {
	return len(a.direct) == 0 && a.downstream == 0 && len(a.application.Coverage) == 0
}

func docReview(c views.Condition) bool {
	return c.Type == views.GapTaskset && c.ID == docs && c.Clear() && c.Result == "met" &&
		(c.Source == "must-pass" || c.Source == "must-pass+standing")
}

func (a *assessment) checkRoot(root views.DeliveryItem) {
	shipment := func(c views.Condition) bool { return c.Type == "ships" }
	checks := func(c views.Condition) bool { return c.Type == views.GapTaskset && c.ID == suite }
	if !slices.Contains([]string{"agreed", "building", "claimed", "specced"}, root.Status) {
		a.direct = append(a.direct, "release is not an agreed, open candidate")
	}
	if !slices.ContainsFunc(root.Conditions, shipment) {
		a.direct = append(a.direct, "no active shipments")
	}
	if !slices.ContainsFunc(root.Conditions, docReview) {
		a.direct = append(a.direct, "missing documentation review on this release")
	}
	if !slices.ContainsFunc(root.Conditions, checks) {
		a.direct = append(a.direct, "missing repository checklist on this release")
	}
}

// The caller has just run the suite on this tag. Only its pending result
// on the selected release can be supplied by that run. Never infer a
// predecessor's result, or override a failed or uncertain observation.
func freshSuite(c views.Condition) bool {
	return c.Type == views.GapTaskset && c.ID == suite && !c.Passed && c.Result == "" &&
		!c.Failed && c.Unknown == "" && c.Review == "" && c.Why == ""
}

func assess(tag, commit string, report views.Readiness, mode string) (assessment, error) {
	a := assessment{application: approval{Tag: tag, Commit: commit, Coverage: make(map[string]coverage)}}
	id := strings.ReplaceAll(tag, ".", "-")
	if report.ID != id || report.Delivery == nil || len(report.Delivery.Items) == 0 {
		return a, fmt.Errorf("expected the complete delivery report for %s", id)
	}
	root := report.Delivery.Items[0]
	if root.ID != id || root.Kind != "release" {
		return a, fmt.Errorf("expected release %s", id)
	}
	a.checkRoot(root)
	for i, item := range report.Delivery.Items {
		a.inspectItem(root.ID, i, item, mode)
	}
	for name := range a.application.Coverage {
		slices.Sort(a.application.Coverage[name].Targets)
	}
	return a, nil
}

func (a *assessment) inspectItem(rootID string, index int, item views.DeliveryItem, mode string) {
	for _, limit := range item.Limits {
		a.gap(index, "limit "+limit)
	}
	for _, c := range item.Conditions {
		if c.Clear() || (index == 0 && mode == "check" && freshSuite(c)) {
			continue
		}
		if index > 0 {
			switch {
			case laterDuty(item, c), deferredSpeedCheck(rootID, item, c):
				a.requireReview(c.ID, item.ID)
				continue
			case historicalPlaceOrderReview(item, c):
				a.requireReview("waits-for:"+c.ID, item.ID)
				continue
			}
		}
		a.gap(index, strings.TrimSpace(c.Type+" "+c.ID+" "+c.Title))
	}
}

func (a *assessment) gap(index int, text string) {
	if index == 0 {
		a.direct = append(a.direct, text)
	} else {
		a.downstream++
	}
}
