package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// DutyStatus tells whether a standing taskset duty applied when a verified item was accepted.
type DutyStatus string

const (
	// DutyAtAcceptance means the standing taskset existed and applied to the item at its acceptance commit.
	DutyAtAcceptance DutyStatus = "at-acceptance"
	// DutyAfterAcceptance means the standing taskset was added or broadened after the item's acceptance.
	DutyAfterAcceptance DutyStatus = "after-acceptance"
	// DutyHistoryUnavailable means git history or the acceptance commit snapshot is missing.
	DutyHistoryUnavailable DutyStatus = "history-unavailable"
)

// HistorySource reads item timestamps and historical store snapshots lazily from git.
type HistorySource struct {
	Times  func() map[string]*history.Times
	Stores func(commits []string) map[string]*store.Model
}

// EvalObs is the criterion, measurement, outcome, and proof observed on an eval at one point in time.
type EvalObs struct {
	Target string `json:"target,omitempty"`
	Value  string `json:"value,omitempty"`
	Result string `json:"result,omitempty"`
	Proof  string `json:"proof,omitempty"`
}

// EvalEvidence keeps a saved must-pass mark separate from a later changed eval observation.
type EvalEvidence struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Result    string   `json:"result,omitempty"`
	Changed   bool     `json:"changed"`
	Available bool     `json:"available"`
	Accepted  *EvalObs `json:"accepted,omitempty"`
	Now       EvalObs  `json:"now"`
}

// Show reports whether the UI or CLI must disclose this evidence instead of staying silent.
func (ev EvalEvidence) Show() bool { return ev.Changed || !ev.Available }

type evalSnap struct {
	obs EvalObs
	sat bool
}

type evidenceCache struct {
	x              *index.Index
	p              *preset.Preset
	r              *road
	src            HistorySource
	loaded         bool
	standingLoaded bool
	times          map[string]*history.Times
	stores         map[string]*store.Model
	former         map[string][]string
}

// MemoHistory caches Times once so callers sharing one HistorySource avoid repeated git log walks.
func MemoHistory(src HistorySource) HistorySource {
	var done bool
	var cached map[string]*history.Times
	return HistorySource{
		Times: func() map[string]*history.Times {
			if !done {
				done = true
				if src.Times != nil {
					cached = src.Times()
				}
			}
			return cached
		},
		Stores: src.Stores,
	}
}

func newEvidenceCache(x *index.Index, p *preset.Preset, r *road, src HistorySource) *evidenceCache {
	return &evidenceCache{
		x:      x,
		p:      p,
		r:      r,
		src:    src,
		stores: map[string]*store.Model{},
		former: map[string][]string{},
	}
}

func (c *evidenceCache) ensureTimes() map[string]*history.Times {
	if !c.loaded {
		c.loaded = true
		if c.src.Times != nil {
			c.times = c.src.Times()
		}
	}
	return c.times
}

func isAcceptedRow(p *preset.Preset, r index.Row) bool {
	return r.Status == p.DoneStatus || (p.IsSide(r.Status) && r.From == p.DoneStatus)
}

func acceptanceMoveIn(p *preset.Preset, t *history.Times) (history.Move, bool) {
	if t == nil {
		return history.Move{}, false
	}
	idx := -1
	for i, m := range slices.Backward(t.Moves) {
		if m.Status == p.DoneStatus {
			idx = i
			break
		}
	}
	if idx < 0 {
		return history.Move{}, false
	}
	for idx > 1 {
		prev := prevDoneBeforeSide(p, t.Moves, idx)
		if prev < 0 {
			break
		}
		idx = prev
	}
	return t.Moves[idx], true
}

func prevDoneBeforeSide(p *preset.Preset, moves []history.Move, idx int) int {
	j := idx - 1
	for j >= 0 && p.IsSide(moves[j].Status) {
		j--
	}
	if j < idx-1 && j >= 0 && moves[j].Status == p.DoneStatus {
		return j
	}
	return -1
}

func (c *evidenceCache) acceptanceMove(id string) (*history.Move, bool) {
	times := c.ensureTimes()
	if times == nil {
		return nil, false
	}
	m, ok := acceptanceMoveIn(c.p, times[id])
	if !ok {
		return nil, true
	}
	return &m, true
}

func (c *evidenceCache) storeAt(commit string) *store.Model {
	if commit == "" {
		return nil
	}
	if m, ok := c.stores[commit]; ok {
		return m
	}
	c.loadCommits([]string{commit})
	return c.stores[commit]
}

func (c *evidenceCache) loadCommits(commits []string) {
	if c.src.Stores == nil {
		return
	}
	var missing []string
	seen := map[string]bool{}
	for _, sha := range commits {
		if sha == "" || seen[sha] {
			continue
		}
		if _, ok := c.stores[sha]; !ok {
			seen[sha] = true
			missing = append(missing, sha)
		}
	}
	if len(missing) == 0 {
		return
	}
	loaded := c.src.Stores(missing)
	for _, sha := range missing {
		c.stores[sha] = loaded[sha]
	}
}

func (c *evidenceCache) preloadItems(ids []string) {
	var commits []string
	for _, id := range ids {
		row, ok := c.r.byID[id]
		if !ok || !c.needsCommit(row) {
			continue
		}
		if acc, hasGit := c.acceptanceMove(id); hasGit && acc != nil && acc.Commit != "" {
			commits = append(commits, acc.Commit)
		}
	}
	c.loadCommits(commits)
}

func (c *evidenceCache) preloadStanding() {
	if c.standingLoaded {
		return
	}
	c.standingLoaded = true
	var commits []string
	for _, row := range c.r.byID {
		if row.Status != c.p.DoneStatus {
			continue
		}
		if acc, hasGit := c.acceptanceMove(row.ID); hasGit && acc != nil && acc.Commit != "" && c.hasUnpassedStanding(row) {
			commits = append(commits, acc.Commit)
		}
	}
	c.loadCommits(commits)
}

func (c *evidenceCache) hasUnpassedStanding(row index.Row) bool {
	for _, ts := range c.r.tasksets {
		if !slices.Contains(c.r.pass[row.ID], ts.ID) && c.r.standingApplies(ts, row) {
			return true
		}
	}
	return false
}

func (c *evidenceCache) needsCommit(row index.Row) bool {
	if row.Status == c.p.DoneStatus && c.hasUnpassedStanding(row) {
		return true
	}
	if !isAcceptedRow(c.p, row) {
		return false
	}
	for _, dst := range c.r.pass[row.ID] {
		if target, ok := c.r.byID[dst]; ok && isEvalKind(c.p, target.Kind) {
			return true
		}
	}
	return false
}

func (c *evidenceCache) preloadPage(links []index.LinkRow) {
	var commits []string
	seenSrc := map[string]bool{}
	for _, l := range links {
		if sha := c.pageLinkCommit(l, seenSrc); sha != "" {
			commits = append(commits, sha)
		}
	}
	c.loadCommits(commits)
}

func (c *evidenceCache) pageLinkCommit(l index.LinkRow, seenSrc map[string]bool) string {
	if l.Type != c.p.PassLink || seenSrc[l.Src] {
		return ""
	}
	src, okSrc := c.r.byID[l.Src]
	dst, okDst := c.r.byID[l.Dst]
	if !okSrc || !okDst || !isEvalKind(c.p, dst.Kind) || !isAcceptedRow(c.p, src) {
		return ""
	}
	seenSrc[l.Src] = true
	if acc, hasGit := c.acceptanceMove(l.Src); hasGit && acc != nil {
		return acc.Commit
	}
	return ""
}

func isEvalKind(p *preset.Preset, kind string) bool {
	k, ok := p.Kind(kind)
	return ok && k.Eval
}

func (c *evidenceCache) formerIDs(id string) []string {
	if was, ok := c.former[id]; ok {
		return was
	}
	var was []string
	if c.x != nil {
		was, _ = c.x.Was(id)
	}
	c.former[id] = was
	return was
}

func (c *evidenceCache) findInModel(m *store.Model, id string) *store.Item {
	if m == nil {
		return nil
	}
	if it := m.Items[id]; it != nil {
		return it
	}
	for _, old := range c.formerIDs(id) {
		if it := m.Items[old]; it != nil {
			return it
		}
	}
	return nil
}

func (c *evidenceCache) standingDuty(target, ts index.Row) DutyStatus {
	if target.Status != c.p.DoneStatus {
		return ""
	}
	acc, hasGit := c.acceptanceMove(target.ID)
	if !hasGit || acc == nil {
		return DutyHistoryUnavailable
	}
	if acc.Commit == "" {
		return DutyAtAcceptance
	}
	mAt := c.storeAt(acc.Commit)
	targetAt := c.findInModel(mAt, target.ID)
	if mAt == nil || targetAt == nil {
		return DutyHistoryUnavailable
	}
	tsAt := c.findInModel(mAt, ts.ID)
	if tsAt == nil || !standingAppliesInModel(c.p, mAt, tsAt, targetAt) {
		return DutyAfterAcceptance
	}
	return DutyAtAcceptance
}

func standingAppliesInModel(p *preset.Preset, m *store.Model, ts, target *store.Item) bool {
	if ts.Kind != p.TasksetKind() || !slices.Contains(ts.On, target.Kind) {
		return false
	}
	if tsMod := moduleInModel(m, ts); tsMod != "" && moduleInModel(m, target) != tsMod {
		return false
	}
	if len(ts.Scopes) == 0 || scopesOverlap(ts.Scopes, target.Scopes) {
		return true
	}
	return deliveredScopeOverlap(p, m, ts, target)
}

func deliveredScopeOverlap(p *preset.Preset, m *store.Model, ts, target *store.Item) bool {
	if target.Kind != p.CheckpointKind() || len(target.Scopes) > 0 {
		return false
	}
	for _, l := range target.Links {
		if l.Type == p.DeliveryLink {
			if w := m.Items[l.Target]; w != nil && !p.IsAway(w.Status) && scopesOverlap(ts.Scopes, w.Scopes) {
				return true
			}
		}
	}
	return false
}

func moduleInModel(m *store.Model, it *store.Item) string {
	seen := map[string]bool{}
	for cur := it; cur != nil && !seen[cur.ID]; cur = m.Items[cur.Parent] {
		seen[cur.ID] = true
		if cur.Kind == "module" {
			return cur.ID
		}
	}
	return ""
}

func (c *evidenceCache) evalEvidenceFor(src index.Row, linkRes string, eval index.Row) EvalEvidence {
	now := snapOfRow(c.p, eval)
	ev := EvalEvidence{ID: eval.ID, Title: eval.Title, Result: linkRes, Now: now.obs}
	if !isAcceptedRow(c.p, src) {
		ev.Available = linkRes == "" || c.p.Passes(linkRes) == now.sat
		ev.Changed = !ev.Available
		return ev
	}
	acc, hasGit := c.acceptanceMove(src.ID)
	if !hasGit || acc == nil {
		return c.unresolvedEvidence(ev, linkRes, now)
	}
	if acc.Commit == "" {
		ev.Available = linkRes == "" || c.p.Passes(linkRes) == now.sat
		ev.Changed = !ev.Available
		return ev
	}
	evalAt := c.findInModel(c.storeAt(acc.Commit), eval.ID)
	if evalAt == nil {
		return c.unresolvedEvidence(ev, linkRes, now)
	}
	return c.resolvedEvidence(ev, linkRes, now, evalAt)
}

func (c *evidenceCache) unresolvedEvidence(ev EvalEvidence, linkRes string, now evalSnap) EvalEvidence {
	if linkRes != "" && c.p.Passes(linkRes) != now.sat {
		ev.Changed = true
	}
	return ev
}

func (c *evidenceCache) resolvedEvidence(ev EvalEvidence, linkRes string, now evalSnap, evalAt *store.Item) EvalEvidence {
	acc := snapOfItem(c.p, evalAt)
	if linkRes != "" && c.p.Passes(linkRes) != acc.sat {
		ev.Changed = true
		return ev
	}
	ev.Available = true
	ev.Result = linkRes
	if ev.Result == "" {
		ev.Result = outcomeWord(c.p, acc)
	}
	ev.Accepted = &acc.obs
	ev.Changed = acc.obs != now.obs || acc.sat != now.sat
	return ev
}

func snapOfRow(p *preset.Preset, r index.Row) evalSnap {
	return evalSnap{
		obs: EvalObs{Target: r.Target, Value: r.Value, Result: r.Result, Proof: r.Proof},
		sat: EvalSatisfied(p, r),
	}
}

func snapOfItem(p *preset.Preset, it *store.Item) evalSnap {
	return evalSnap{
		obs: EvalObs{Target: it.Target, Value: it.Value, Result: it.Result, Proof: it.Proof},
		sat: p.EvalSatisfied(it.Class, it.Value, it.Result, it.Proof),
	}
}

func outcomeWord(p *preset.Preset, s evalSnap) string {
	if s.sat && len(p.Results) > 0 {
		return p.Results[0]
	}
	if !s.sat && len(p.Results) > 1 {
		return p.Results[1]
	}
	return ""
}
