package cli

import (
	"cmp"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

type deliveryPrinter struct {
	*call
	full  bool
	cut   *cut
	shown map[string]engine.EvalObs
}

func (p deliveryPrinter) print(r engine.Readiness) {
	p.refs.Mark()
	p.shown = make(map[string]engine.EvalObs)
	direct, delivery := "ready", "ready"
	if !r.Ready {
		direct = "gaps"
	}
	if !r.Delivery.Ready {
		delivery = "needs attention"
	}
	p.printf("%s  direct %s  delivery %s  (one path per item)\n", r.ID, direct, delivery)
	hidden := 0
	for _, item := range r.Delivery.Items {
		hidden += p.printItem(item)
	}
	if hidden > 0 {
		p.printf("  %d met conditions omitted (--full shows all conditions and proof)\n", hidden)
	}
	for _, m := range r.Reminders {
		p.printf("%s  reminder  -  %s\n", r.ID, m)
	}
}

func (p deliveryPrinter) printItem(item engine.DeliveryItem) int {
	path := strings.Join(item.Path, " ")
	marked := false
	mark := func() {
		if !marked {
			p.cut.mark(item.ID, item.Title, p.refs)
			marked = true
		}
	}
	if len(item.Path) == 1 || p.full {
		mark()
		p.heading(path, item)
	}
	for _, limit := range item.Limits {
		mark()
		p.printf("  limit  %s  %s\n", path, limit)
	}
	hidden := 0
	for _, c := range item.Conditions {
		if !p.full && c.Clear() && !remeasured(c) {
			hidden++
			continue
		}
		mark()
		p.printCondition(path, item, c)
	}
	for _, o := range item.Observations {
		mark()
		p.printf("  observation  %s %s %s  %s  %s\n", path, o.Source, o.ID, o.Title, p.observed(o))
	}
	return hidden
}

// remeasured says that an eval came to something else since the item was accepted with it.
func remeasured(c engine.Condition) bool { return c.Evidence != nil && c.Evidence.Show() }

func (p deliveryPrinter) heading(path string, item engine.DeliveryItem) {
	p.printf("  %s  %s  %s  %s", path, item.Kind, item.Status, item.Title)
	if item.AcceptedAt != "" {
		p.printf("  [accepted at %.10s]", item.AcceptedAt)
	}
	if item.Proof != "" {
		p.printf("  [proof %s]", item.Proof)
	}
	p.printf("\n")
}

func (p deliveryPrinter) observed(o engine.Observation) string {
	switch {
	case o.Now == nil:
		return cmp.Or(o.Status, "-")
	case p.full:
		return formatObs(*o.Now, engine.EvalObs{})
	case o.Now.Result != "":
		return o.Now.Result
	case o.Now.Value != "":
		return "recorded"
	default:
		return "not measured"
	}
}

func conditionLabel(c engine.Condition) string {
	if c.Clear() {
		return "met"
	}
	var labels []string
	if !c.Passed {
		labels = append(labels, "gap")
	}
	if c.Failed {
		labels = append(labels, "failed")
	}
	if c.Review != "" {
		labels = append(labels, "review")
	}
	if c.Unknown != "" {
		labels = append(labels, "unknown")
	}
	return strings.Join(labels, "+")
}

func (p deliveryPrinter) printCondition(path string, item engine.DeliveryItem, c engine.Condition) {
	p.printf("  %s  %s %s", conditionLabel(c), path, c.Type)
	p.requirement(c)
	if p.full || !c.Clear() {
		p.evidence(c)
	} else {
		// One eval is often required at many stops, so its two runs stand in the full text alone.
		p.printf("  measured again since acceptance")
	}
	if c.Review != "" {
		p.printf("  %s", c.Review)
		if !p.full && item.Proof != "" && len(item.Path) > 1 {
			p.printf("  [proof %s]", item.Proof)
		}
	}
	p.printf("\n")
}

func (p deliveryPrinter) requirement(c engine.Condition) {
	if c.Type == engine.GapProof && !c.Passed {
		p.printf("  no proof yet")
	}
	if c.ID != "" {
		p.printf(" %s  %s", c.ID, c.Title)
	}
	if c.Source != "" {
		p.printf("  [%s]", c.Source)
	}
	if c.Status != "" {
		p.printf("  %s", c.Status)
	}
	if c.Result != "" {
		p.printf("  [result %s]", c.Result)
	}
	if c.Why != "" {
		p.printf("%s", gapWhy(engine.Gap{Why: c.Why}))
	}
}

func (p deliveryPrinter) evidence(c engine.Condition) {
	ev := c.Evidence
	if ev != nil {
		p.measurement(*ev)
		if !ev.Available && c.Unknown == unavailableLabel(*ev) {
			return
		}
	}
	if c.Unknown != "" {
		p.printf("  %s", c.Unknown)
	}
}

func (p deliveryPrinter) measurement(ev engine.EvalEvidence) {
	// One eval can affect many checkpoints. Keep each acceptance and
	// current result on its own path, but print the same run only once.
	if !p.full && (ev.Now.Value != "" || ev.Now.Proof != "") {
		if p.shown[ev.ID] == ev.Now {
			ev.Now.Value, ev.Now.Proof = "same observation above (--full for details)", ""
		} else {
			p.shown[ev.ID] = ev.Now
		}
	}
	if !ev.Show() {
		p.printf("  now: %s", formatObs(ev.Now, engine.EvalObs{}))
		return
	}
	p.printf("  %s", evidenceDetail(ev))
	if p.full && ev.Accepted != nil && ev.Now.Target != "" && ev.Now.Target == ev.Accepted.Target {
		p.printf("  [target %s]", ev.Now.Target)
	}
}
