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

func (in PageInput) fillReleaseChecks(x *index.Index, p *preset.Preset, rows []index.Row, data *pageData) error {
	ships, ok := p.LinkType(p.ShipLink)
	if !ok {
		return nil
	}
	var ids []string
	var releases []*pageItem
	for i := range data.Items {
		it := &data.Items[i]
		if slices.Contains(ships.From, it.Kind) && !p.IsAway(it.Status) {
			ids = append(ids, it.ID)
			releases = append(releases, it)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	audit := auditReminders(p, rows, in.Dir, in.Held)
	reports, err := DeliveryOf(x, p, ids, in.History, audit)
	if err != nil {
		return err
	}
	for i, report := range reports {
		releases[i].Delivery = releaseFacts(p, report)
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
