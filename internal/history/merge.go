package history

import (
	"cmp"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/pack"
	"github.com/jinhuang712/pmo/internal/store"
)

const maxMergeDepth = 8

type originPick struct {
	move     *Move
	fromBase bool
}

type sideResult struct {
	sw      *walk
	baseSHA string
	base    *store.Model
	ok      bool
}

func markUnresolved(w *walk, ids []string) {
	for _, id := range ids {
		if t := w.times[id]; t != nil && len(t.Moves) > 0 {
			t.Moves[len(t.Moves)-1].Unresolved = true
		}
	}
}

func markAllUnresolved(w *walk, m *store.Model) {
	for id := range m.Items {
		if t := w.times[id]; t != nil && len(t.Moves) > 0 {
			t.Moves[len(t.Moves)-1].Unresolved = true
		}
	}
}

func markUnresolvedMap(w *walk, ids map[string]bool) {
	for id := range ids {
		if t := w.times[id]; t != nil && len(t.Moves) > 0 {
			t.Moves[len(t.Moves)-1].Unresolved = true
		}
	}
}

func (p place) resolveMergeMoves(w *walk, v version, moved []string, depth int) {
	if len(v.parents) < 2 {
		return
	}
	if depth >= maxMergeDepth {
		markUnresolved(w, moved)
		return
	}
	unresolved := make(map[string]bool, len(moved))
	for _, id := range moved {
		unresolved[id] = true
	}
	if p.walkSideParents(w, v, unresolved, depth) && len(unresolved) > 0 {
		markUnresolvedMap(w, unresolved)
	}
}

func (p place) walkSideParents(w *walk, v version, unresolved map[string]bool, depth int) bool {
	p1 := v.parents[0]
	sideIncomplete := false
	for _, sp := range v.parents[1:] {
		if len(unresolved) == 0 {
			return false
		}
		if !p.applySideBranch(w, p1, sp, unresolved, depth) {
			sideIncomplete = true
		}
	}
	return sideIncomplete
}

func (p place) applySideBranch(w *walk, p1, sp string, unresolved map[string]bool, depth int) bool {
	res := p.walkSideBranch(p1, sp, depth)
	if !res.ok {
		return false
	}
	if res.sw == nil {
		return true
	}
	for id := range unresolved {
		if p.resolveOneMergedItem(w, res, id) {
			delete(unresolved, id)
		}
	}
	return true
}

func (p place) resolveOneMergedItem(w *walk, res sideResult, id string) bool {
	t := w.times[id]
	if t == nil || len(t.Moves) == 0 {
		return true
	}
	last := t.Moves[len(t.Moves)-1]
	spItem := findSideItem(res.sw.last, w.last.Items[id])
	if spItem == nil || spItem.Status != last.Status {
		return false
	}
	pick := originMove(res.sw.times[spItem.ID], last.Status)
	if pick.move == nil {
		return false
	}
	p.applyOriginMove(t, pick, findSideItem(res.base, w.last.Items[id]), res.baseSHA)
	return true
}

func (p place) applyOriginMove(t *Times, pick originPick, baseItem *store.Item, baseSHA string) {
	dst := &t.Moves[len(t.Moves)-1]
	if pick.fromBase && canReuseBaseOrigin(baseItem, pick.move) {
		p.setOriginFromPrior(t, dst, pick.move.Status, baseSHA)
		return
	}
	if pick.move.Unresolved {
		dst.Unresolved = true
		return
	}
	dst.Origin = cmp.Or(pick.move.Origin, pick.move.Commit)
}

func canReuseBaseOrigin(baseItem *store.Item, orig *Move) bool {
	return baseItem != nil && baseItem.Status == orig.Status && orig.Proof == baseItem.Proof && !orig.Unresolved && !orig.ClearedResult
}

func (p place) setOriginFromPrior(t *Times, dst *Move, status, baseSHA string) {
	for i := len(t.Moves) - 2; i >= 0; i-- {
		m := t.Moves[i]
		if m.Status != status || m.Commit == "" || baseSHA == "" {
			continue
		}
		if p.git("merge-base", "--is-ancestor", m.Commit, baseSHA).Run() != nil {
			continue
		}
		i = rewindPriorHolds(t, i, status)
		m = t.Moves[i]
		if m.Unresolved {
			dst.Unresolved = true
		} else {
			dst.Origin = cmp.Or(m.Origin, m.Commit)
		}
		return
	}
	dst.Unresolved = true
}

type sideWalker struct {
	p     place
	sw    *walk
	depth int
	gap   bool
}

func (s *sideWalker) step(sv version, data []byte) {
	if sv.afterGap {
		s.gap = true
	}
	m, file, parseErr := parse(data, s.sw.last, s.sw.file)
	if parseErr != nil {
		s.gap = true
		return
	}
	sha, _, _ := strings.Cut(sv.blob, ":")
	smoved := s.sw.step(m, sv.at, sha)
	s.sw.file = file
	if s.gap {
		markAllUnresolved(s.sw, m)
	} else if len(sv.parents) > 1 && len(smoved) > 0 {
		s.p.resolveMergeMoves(s.sw, sv, smoved, s.depth+1)
	}
	s.gap = false
}

func (p place) walkSideBranch(p1, sp string, depth int) sideResult {
	versions, whole, err := p.list(p1 + ".." + sp)
	if err != nil || !whole {
		return sideResult{}
	}
	if len(versions) == 0 {
		return sideResult{ok: true}
	}
	baseSHA, baseModel, baseFile, ok := p.mergeBaseModel(p1, sp)
	if !ok {
		return sideResult{}
	}
	sw := &walk{times: make(map[string]*Times, len(baseModel.Items)), last: baseModel, file: baseFile}
	for id := range baseModel.Items {
		sw.times[id] = &Times{}
	}
	walker := sideWalker{p: p, sw: sw, depth: depth}
	err = readAll(p.git, versions, walker.step)
	return sideResult{sw: sw, baseSHA: baseSHA, base: baseModel, ok: err == nil && !walker.gap}
}

func (p place) mergeBaseModel(p1, sp string) (string, *store.Model, *pack.Pack, bool) {
	out, err := p.git("merge-base", p1, sp).Output()
	if err != nil {
		return "", nil, nil, false
	}
	baseSHA := strings.TrimSpace(string(out))
	if baseSHA == "" || p.git("cat-file", "-e", baseSHA+"^{commit}").Run() != nil {
		return "", nil, nil, false
	}
	m, s, err := p.version(baseSHA + ":" + p.store)
	if err != nil {
		out, lsErr := p.git("ls-tree", "--name-only", baseSHA, "--", ":(top,literal)"+p.store).Output()
		if lsErr != nil || strings.TrimSpace(string(out)) != "" {
			return "", nil, nil, false
		}
		return baseSHA, store.New(), nil, true
	}
	return baseSHA, m, s, true
}

func findSideItem(side *store.Model, cur *store.Item) *store.Item {
	if side == nil || cur == nil {
		return nil
	}
	if it := side.Items[cur.ID]; it != nil {
		return it
	}
	for _, old := range cur.Was {
		if it := side.Items[old]; it != nil {
			return it
		}
	}
	return nil
}

func lastStatusMoveIndex(moves []Move, status string) int {
	for i, m := range slices.Backward(moves) {
		if m.Status == status {
			return i
		}
	}
	return -1
}

func originMove(st *Times, status string) originPick {
	if st == nil {
		return originPick{}
	}
	idx := lastStatusMoveIndex(st.Moves, status)
	if idx < 0 {
		return originPick{}
	}
	return rewindSideHolds(st, idx, status)
}

func rewindPriorHolds(t *Times, idx int, status string) int {
	for idx > 0 {
		j := idx - 1
		for j >= 0 && t.Moves[j].From == status {
			j--
		}
		if j < idx-1 && j >= 0 && t.Moves[j].Status == status && HoldProofUnchanged(t, j, idx) {
			idx = j
			continue
		}
		break
	}
	return idx
}

func rewindSideHolds(st *Times, idx int, status string) originPick {
	idx = rewindPriorHolds(st, idx, status)
	j := idx - 1
	for j >= 0 && st.Moves[j].From == status {
		j--
	}
	if j < 0 && idx > 0 && sideBaseSliceProofUnchanged(st, idx) {
		return originPick{move: &st.Moves[idx], fromBase: true}
	}
	return originPick{move: &st.Moves[idx]}
}

func sideBaseSliceProofUnchanged(st *Times, idx int) bool {
	want := st.Moves[idx].Proof
	for k := range idx {
		m := st.Moves[k]
		if m.Proof != want || m.Unresolved || m.ClearedResult {
			return false
		}
	}
	for _, pm := range st.ProofMoves {
		if moveAfter(st.Moves[idx], pm) && (pm.Proof != want || pm.ClearedResult) {
			return false
		}
	}
	return true
}
