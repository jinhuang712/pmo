package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// The page already contains the items, links and proof. Only keep the
// assessment and the two ends of each outstanding requirement.
type pageDelivery struct {
	Ready    bool      `json:"ready"`
	Contents Work      `json:"contents"`
	Checks   Work      `json:"checks"`
	Gaps     []pageGap `json:"gaps,omitempty"`
}

type pageGap struct {
	On     string `json:"on"`
	ID     string `json:"id,omitempty"`
	Reason string `json:"reason"`
}

// releaseChecks are the releases whose delivery the page shows, by their place in the rows, and the audit of the
// proofs that their checks need.
type releaseChecks struct {
	at    []int
	audit func() []Reminder
}

// startReleaseChecks finds the releases, and starts the audit when there is one.
func (in PageInput) startReleaseChecks(p *preset.Preset, rows []index.Row) releaseChecks {
	var c releaseChecks
	ships, ok := p.LinkType(p.ShipLink)
	if !ok {
		return c
	}
	for i, r := range rows {
		if slices.Contains(ships.From, r.Kind) && !p.IsAway(r.Status) {
			c.at = append(c.at, i)
		}
	}
	if len(c.at) > 0 {
		c.audit = startAudit(p, rows, in.Dir, in.Held)
	}
	return c
}

// fill puts the delivery of each release on its item. The items of the page are in the order of the rows.
func (c releaseChecks) fill(x *index.Index, p *preset.Preset, src HistorySource, data *pageData) error {
	if len(c.at) == 0 {
		return nil
	}
	ids := make([]string, len(c.at))
	for i, at := range c.at {
		ids[i] = data.Items[at].ID
	}
	reports, err := DeliveryOf(x, p, ids, src, c.audit())
	if err != nil {
		return err
	}
	for i, report := range reports {
		data.Items[c.at[i]].Delivery = releaseFacts(p, report)
	}
	return nil
}

func releaseFacts(p *preset.Preset, report Readiness) *pageDelivery {
	f := &pageDelivery{Ready: report.Delivery.Ready}
	for _, item := range report.Delivery.Items {
		if item.ID == report.ID {
			for _, c := range item.Conditions {
				f.count(p, c)
			}
		}
		f.addGaps(item)
	}
	return f
}

// A release can both ship a checkpoint and explicitly wait for it.
// Both links remain visible, but the same gap appears only once.
func (f *pageDelivery) addGaps(item DeliveryItem) {
	if len(item.Limits) > 0 {
		f.Gaps = append(f.Gaps, pageGap{On: item.ID, Reason: "unknown"})
	}
	seen := map[pageGap]bool{}
	for _, c := range item.Conditions {
		if c.Clear() {
			continue
		}
		gap := pageGap{On: item.ID, ID: c.ID, Reason: gapReason(c)}
		if !seen[gap] {
			seen[gap] = true
			f.Gaps = append(f.Gaps, gap)
		}
	}
}

func (f *pageDelivery) count(p *preset.Preset, c Condition) {
	switch c.Type {
	case p.ShipLink:
		f.Contents.Of++
		if c.Passed {
			f.Contents.Done++
		}
	case GapEval, GapTaskset:
		f.Checks.Of++
		if c.Clear() {
			f.Checks.Done++
		}
	}
}

func gapReason(c Condition) string {
	switch {
	case c.Failed:
		return "failed"
	case c.Unknown != "" || c.Why == string(DutyHistoryUnavailable):
		return "unknown"
	case c.Review != "":
		return "review"
	case c.Why == string(DutyAfterAcceptance):
		return "later"
	case c.Type == GapEval || c.Type == GapTaskset:
		return "pending"
	case c.Type == GapBlockedBy:
		return "blocked"
	case c.Type == GapProof:
		return "proof"
	default:
		return "open"
	}
}
