package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func (c *call) render() error {
	var check bool
	c.flags()
	c.fs.BoolVar(&check, "check", false, "write nothing; exit 4 when a doc is out of date")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	sync := c.engine().Render
	if check {
		sync = c.engine().CheckDocs
	}
	results, err := sync()
	if err != nil {
		return err
	}
	return c.reportDocs(results, check)
}

func (c *call) reportDocs(results []engine.DocResult, check bool) error {
	stale := false
	for _, r := range results {
		stale = stale || r.Action == "out-of-date" || r.Action == "missing" || r.Action == "stale" || (check && r.Action == "hand-written")
	}
	switch {
	case c.json:
		if err := c.printJSON(results); err != nil {
			return err
		}
	case check:
		c.sayDocsLeft(results)
		c.printStale(results)
	default:
		c.sayDocsLeft(results)
		c.sayHandWritten(results)
		c.printWritten(results)
		c.sayDocsForVersion(results, byRender)
	}
	if stale {
		return reported()
	}
	return nil
}

// printStale prints each doc that is not as the store would write it. A doc left as a newer pmo wrote it is said on
// stderr, once.
func (c *call) printStale(results []engine.DocResult) {
	for _, r := range results {
		if r.Action != "current" && r.Action != "left" {
			c.printf("%s  %s\n", r.File, r.Action)
		}
	}
}

// printWritten prints a line for each file that render wrote or removed, and then one line that counts the files
// it left as they were. A project has dozens of docs and a run changes few, so a line for each would bury the change.
func (c *call) printWritten(results []engine.DocResult) {
	same := 0
	for _, r := range results {
		switch r.Action {
		case "left", "hand-written":
			continue // said on stderr: a hook reads these lines, and tells a person to commit each doc that is not unchanged
		case "unchanged":
			same++
			continue
		}
		c.printf("%s  %s\n", r.Action, r.File)
	}
	switch same {
	case 0:
	case 1:
		c.printf("unchanged  1 file\n")
	default:
		c.printf("unchanged  %d files\n", same)
	}
}

// sayHandWritten says on stderr which docs were not written because a file that pmo did not write lies in their place.
// It is said on every write, until the person moves the file away: their text may be nowhere else.
func (c *call) sayHandWritten(results []engine.DocResult) {
	for _, r := range results {
		if r.Action == "hand-written" {
			_, _ = fmt.Fprintf(c.env.Stderr, "pmo: kept %s: a file that pmo did not write lies where this doc goes, and pmo does not write over it; move it away and bring what it says into items, and the next write puts the doc there\n", r.File)
		}
	}
}

// sayDocsLeft says, once, that the docs were left as a newer pmo wrote them, and which versions the two are.
func (c *call) sayDocsLeft(results []engine.DocResult) {
	n, by := 0, ""
	for _, r := range results {
		if r.Action == "left" {
			n, by = n+1, r.By
		}
	}
	if n == 0 {
		return
	}
	docs := "docs"
	if n == 1 {
		docs = "doc"
	}
	_, _ = fmt.Fprintf(c.env.Stderr, "pmo: left %d %s as pmo %s wrote them; this is pmo %s, which is older and does not write over them: upgrade pmo\n", n, docs, by, Version)
}

// writer says what wrote the docs: render, or a change of the store.
type writer int

const (
	byRender writer = iota
	byChange
)

// sayDocsForVersion says, once, which docs were written again only because this pmo writes them otherwise than the
// older one that wrote them, so that they go in a commit of their own and not inside unrelated work. A change of the
// store that wrote them does not touch them.
func (c *call) sayDocsForVersion(results []engine.DocResult, by writer) {
	var files, older []string
	for _, r := range results {
		if r.ForVersion {
			files = append(files, r.File)
			older = append(older, r.By)
		}
	}
	if len(files) == 0 || c.dry {
		return
	}
	them, was, own := "them", "were", "their"
	if len(files) == 1 {
		them, was, own = "it", "was", "its"
	}
	what := plural(len(files), "doc", "docs") + " " + was + " written again"
	apart := "apart from other work"
	if by == byChange {
		what = "this change also wrote " + plural(len(files), "doc", "docs") + " again that it does not touch,"
		apart = "apart from this change"
	}
	_, _ = fmt.Fprintf(c.env.Stderr, "pmo: note: %s only because %s wrote %s and this pmo %s writes %s otherwise; commit %s on %s own, %s: %s\n",
		what, olderWriters(older), them, Version, them, them, own, apart, strings.Join(files, ", "))
}

// olderWriters names the older versions of pmo that wrote the docs: one, or the newest and those before it.
func olderWriters(by []string) string {
	newest := by[0]
	for _, v := range by {
		if engine.NewerRelease(v, newest) {
			newest = v
		}
	}
	if slices.ContainsFunc(by, func(v string) bool { return v != newest }) {
		return "pmo " + newest + " and before"
	}
	return "pmo " + newest
}

type checkOptions struct {
	reminders, delivery, full bool
	cut                       cutOptions
}

func (c *call) check() error {
	var opts checkOptions
	c.flags()
	c.cutFlags(&opts.cut)
	c.fs.BoolVar(&opts.delivery, "delivery", false, "with IDs, also assess required work and prerequisites through verified items. Exit 4 for gaps, failed observations, review or uncertainty")
	c.fs.BoolVar(&opts.full, "full", false, "with --delivery, show every condition and proof in text. JSON always includes them")
	c.fs.BoolVar(&opts.reminders, "reminders", false, "print every reminder on stdout, in place of the problems (cut at 8 KB; --page and --whole print past it)")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.validateCut(opts.cut); err != nil {
		return err
	}
	if err := opts.validate(pos); err != nil {
		return err
	}
	if len(pos) > 0 {
		return c.checkReady(pos, opts)
	}
	return c.checkStore(opts)
}

func (opts checkOptions) validate(pos []string) error {
	if opts.delivery && len(pos) == 0 {
		return usageErr("check: --delivery needs at least one item")
	}
	if opts.full && !opts.delivery {
		return usageErr("check: --full needs --delivery")
	}
	if len(pos) > 0 && opts.reminders {
		return usageErr("check: --reminders lists the reminders of the whole store; check <id> gives those of an item")
	}
	return nil
}

func (c *call) checkStore(opts checkOptions) error {
	found, err := c.engine().Check()
	if err != nil {
		return err
	}
	if opts.reminders {
		return c.printReminders(found.Reminders, opts.cut)
	}
	for _, r := range found.Reminders {
		if len(r.IDs) > 0 && !r.Files {
			c.refs.Mark()
		}
		_, _ = fmt.Fprintf(c.env.Stderr, "pmo: reminder: %s\n", r)
	}
	return c.reportProblems(found.Problems, opts.cut)
}

// reportProblems prints the problems, and ends the command with the code that says there are some.
func (c *call) reportProblems(problems []engine.Problem, o cutOptions) error {
	var err error
	if c.json {
		err = c.printJSON(problems)
	} else {
		err = c.printProblemsText(problems, o)
	}
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		return reported()
	}
	return nil
}

func (c *call) printProblemsText(problems []engine.Problem, o cutOptions) error {
	return c.printCut(o, func(*cut) {
		for _, p := range problems {
			if p.ID != "" && p.ID[0] != '.' { // .settings is no item
				c.refs.Mark()
			}
			c.printf("%s\n", p)
		}
	})
}

// checkReady says for each item what stands between it and its done status, and ends the command with the code that
// says there is something when any item has a gap.
func (c *call) checkReady(ids []string, opts checkOptions) error {
	read := c.engine().Ready
	if opts.delivery {
		read = c.engine().Delivery
	}
	ready, err := read(ids)
	if err != nil {
		return err
	}
	if err := c.printReadiness(ready, opts); err != nil {
		return err
	}
	if slices.ContainsFunc(ready, func(r engine.Readiness) bool { return !r.Ready || (r.Delivery != nil && !r.Delivery.Ready) }) {
		return reported()
	}
	return nil
}

func (c *call) printReadiness(ready []engine.Readiness, opts checkOptions) error {
	if !c.json {
		return c.printCut(opts.cut, func(k *cut) {
			for _, r := range ready {
				if r.Delivery != nil {
					deliveryPrinter{call: c, full: opts.full, cut: k}.print(r)
				} else {
					k.mark(r.ID, r.ID, c.refs)
					c.printReady(r)
				}
			}
		})
	}
	if len(ready) == 1 {
		return c.printJSON(ready[0])
	}
	return c.printJSON(ready)
}

// gapWhy notes after a gap that no link records why the item waits, as a tree of the waits notes it.
func gapWhy(g engine.Gap) string {
	if g.Uncommitted {
		return "  (uncommitted)"
	}
	if w, ok := waitWhy[g.Why]; ok {
		return "  (" + w + ")"
	}
	return ""
}

func (c *call) printReady(r engine.Readiness) {
	c.refs.Mark()
	if r.Ready {
		c.printf("%s  ready\n", r.ID)
	}
	for _, g := range r.Gaps {
		if g.Gap == engine.GapProof {
			c.printf("%s  %s  -  %s\n", r.ID, g.Gap, g.Title)
			continue
		}
		c.printf("%s  %s  %s  %s%s\n", r.ID, g.Gap, g.ID, g.Title, gapWhy(g))
	}
	for _, w := range r.Subwork {
		c.printf("%s  subwork  %s\n", r.ID, w.Text(c.refs))
	}
	for _, ev := range r.Evidence {
		c.printf("%s  evidence  %s  %s\n", r.ID, ev.ID, formatEvidence(ev))
	}
	for _, m := range r.Reminders {
		c.printf("%s  reminder  -  %s\n", r.ID, m)
	}
}

func formatEvidence(ev engine.EvalEvidence) string {
	return ev.Title + " — " + evidenceDetail(ev)
}

func evidenceDetail(ev engine.EvalEvidence) string {
	var head string
	var other engine.EvalObs
	if ev.Available && ev.Accepted != nil {
		other = *ev.Accepted
		head = "accepted: " + formatObs(*ev.Accepted, ev.Now)
	} else {
		head = unavailableLabel(ev)
	}
	return fmt.Sprintf("%s; now: %s", head, formatObs(ev.Now, other))
}

func unavailableLabel(ev engine.EvalEvidence) string {
	switch ev.Context {
	case "unconfirmed":
		return "not confirmed for this checkpoint"
	case "open", "saved":
		if ev.Result == "" {
			return "acceptance evidence unavailable"
		}
		if ev.Result == "missed" {
			return "saved as missed, original value unavailable"
		}
		return "saved as passed, original value unavailable"
	case "late-link":
		if ev.Result == "missed" {
			return "saved as missed, not required at acceptance"
		}
		if ev.Result == "" {
			return "not required at acceptance"
		}
		return "saved as passed, not required at acceptance"
	}
	switch ev.Result {
	case "missed":
		return "missed at acceptance, original value unavailable"
	case "":
		return "acceptance evidence unavailable"
	default:
		return "passed at acceptance, original value unavailable"
	}
}

func formatObs(obs, other engine.EvalObs) string {
	var parts []string
	if obs.Value != "" {
		v := obs.Value
		if obs.Result != "" {
			v += " (" + obs.Result + ")"
		}
		parts = append(parts, v)
	} else if obs.Result != "" {
		parts = append(parts, obs.Result)
	}
	if obs.Target != "" && obs.Target != other.Target {
		parts = append(parts, "[target "+obs.Target+"]")
	}
	if obs.Proof != "" {
		parts = append(parts, "[proof "+obs.Proof+"]")
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, " ")
}
