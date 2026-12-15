package history

import (
	"cmp"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/store"
)

const maxMergeDepth = 8

type originPick struct {
	move     *Move
	fromBase bool
}

func markUnresolved(w *walk, ids []string) {
	for _, id := range ids {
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
	sw, baseModel, ok := p.walkSideBranch(p1, sp, depth)
	if !ok {
		return false
	}
	if sw == nil {
		return true
	}
	for id := range unresolved {
		if resolveOneMergedItem(w, sw, baseModel, id) {
			delete(unresolved, id)
		}
	}
	return true
}

func resolveOneMergedItem(w, sw *walk, baseModel *store.Model, id string) bool {
	t := w.times[id]
	if t == nil || len(t.Moves) == 0 {
		return true
	}
	last := t.Moves[len(t.Moves)-1]
	spItem := findSideItem(sw.last, w.last.Items[id])
	if spItem == nil || spItem.Status != last.Status {
		return false
	}
	pick := originMove(sw.times[spItem.ID], last.Status)
	if pick.move == nil {
		return false
	}
	applyOriginMove(t, pick, findSideItem(baseModel, w.last.Items[id]))
	return true
}

func applyOriginMove(t *Times, pick originPick, baseItem *store.Item) {
	dst := &t.Moves[len(t.Moves)-1]
	if pick.fromBase && canReuseBaseOrigin(baseItem, pick.move) {
		setOriginFromPrior(t, dst, pick.move.Status)
		return
	}
	if pick.move.Unresolved {
		dst.Unresolved = true
		return
	}
	dst.Origin = cmp.Or(pick.move.Origin, pick.move.Commit)
}

func canReuseBaseOrigin(baseItem *store.Item, orig *Move) bool {
	return baseItem != nil && baseItem.Status == orig.Status && orig.Proof == baseItem.Proof && !orig.Unresolved
}

func setOriginFromPrior(t *Times, dst *Move, status string) {
	for i := len(t.Moves) - 2; i >= 0; i-- {
		if t.Moves[i].Status == status {
			if t.Moves[i].Unresolved {
				dst.Unresolved = true
			} else {
				dst.Origin = cmp.Or(t.Moves[i].Origin, t.Moves[i].Commit)
			}
			return
		}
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
	m, sums, parseErr := parse(data, s.sw.last, s.sw.sums)
	if parseErr != nil {
		s.gap = true
		return
	}
	sha, _, _ := strings.Cut(sv.blob, ":")
	smoved := s.sw.step(m, sv.at, sha)
	s.sw.sums = sums
	if s.gap {
		markUnresolved(s.sw, smoved)
	} else if len(sv.parents) > 1 && len(smoved) > 0 {
		s.p.resolveMergeMoves(s.sw, sv, smoved, s.depth+1)
	}
	s.gap = false
}

func (p place) walkSideBranch(p1, sp string, depth int) (*walk, *store.Model, bool) {
	versions, whole, err := p.list(p1 + ".." + sp)
	if err != nil || !whole {
		return nil, nil, false
	}
	if len(versions) == 0 {
		return nil, nil, true
	}
	baseModel, baseSums, ok := p.mergeBaseModel(p1, sp)
	if !ok {
		return nil, nil, false
	}
	sw := &walk{times: make(map[string]*Times, len(baseModel.Items)), last: baseModel, sums: baseSums}
	for id := range baseModel.Items {
		sw.times[id] = &Times{}
	}
	walker := sideWalker{p: p, sw: sw, depth: depth}
	err = readAll(p.git, versions, walker.step)
	return sw, baseModel, err == nil && !walker.gap
}

func (p place) mergeBaseModel(p1, sp string) (*store.Model, sums, bool) {
	out, err := p.git("merge-base", p1, sp).Output()
	if err != nil {
		return nil, nil, false
	}
	baseSHA := strings.TrimSpace(string(out))
	if baseSHA == "" || p.git("cat-file", "-e", baseSHA+"^{commit}").Run() != nil {
		return nil, nil, false
	}
	m, s, err := p.version(baseSHA + ":" + p.store)
	if err != nil {
		out, lsErr := p.git("ls-tree", "--name-only", baseSHA, "--", ":(top,literal)"+p.store).Output()
		if lsErr != nil || strings.TrimSpace(string(out)) != "" {
			return nil, nil, false
		}
		return store.New(), nil, true
	}
	return m, s, true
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

func rewindSideHolds(st *Times, idx int, status string) originPick {
	for idx > 0 {
		j := idx - 1
		for j >= 0 && st.Moves[j].From == status {
			j--
		}
		if j < idx-1 && j >= 0 && st.Moves[j].Status == status && sideHoldProofUnchanged(st, j, idx) {
			idx = j
			continue
		}
		if j < 0 && idx > 0 && sideBaseSliceProofUnchanged(st, idx) {
			return originPick{move: &st.Moves[idx], fromBase: true}
		}
		break
	}
	return originPick{move: &st.Moves[idx]}
}

func sideProofBeforeHold(st *Times, j int) string {
	proof := st.Moves[j].Proof
	for _, pm := range st.ProofMoves {
		if sideMoveAfter(pm, st.Moves[j]) && sideMoveAfter(st.Moves[j+1], pm) {
			proof = pm.Proof
		}
	}
	return proof
}

func sideHoldProofUnchanged(st *Times, j, idx int) bool {
	want := sideProofBeforeHold(st, j)
	if st.Moves[idx].Proof != want || st.Moves[idx].Unresolved {
		return false
	}
	for k := j + 1; k < idx; k++ {
		if st.Moves[k].Proof != want || st.Moves[k].Unresolved {
			return false
		}
	}
	for _, pm := range st.ProofMoves {
		if sideMoveAfter(pm, st.Moves[j+1]) && sideMoveAfter(st.Moves[idx], pm) && pm.Proof != want {
			return false
		}
	}
	return true
}

func sideBaseSliceProofUnchanged(st *Times, idx int) bool {
	want := st.Moves[idx].Proof
	for k := range idx {
		if st.Moves[k].Proof != want || st.Moves[k].Unresolved {
			return false
		}
	}
	for _, pm := range st.ProofMoves {
		if sideMoveAfter(st.Moves[idx], pm) && pm.Proof != want {
			return false
		}
	}
	return true
}

func sideMoveAfter(a, b Move) bool {
	if a.Step > 0 || b.Step > 0 {
		return a.Step > b.Step
	}
	return a.At > b.At
}
