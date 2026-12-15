package history

import (
	"cmp"
	"strings"

	"github.com/jinhuang712/pmo/internal/store"
)

const maxMergeDepth = 8

func (p place) resolveMergeMoves(w *walk, v version, moved []string, depth int) {
	if depth >= maxMergeDepth || len(v.parents) < 2 {
		return
	}
	unresolved := make(map[string]bool, len(moved))
	for _, id := range moved {
		unresolved[id] = true
	}
	p1 := v.parents[0]
	for _, sp := range v.parents[1:] {
		if len(unresolved) == 0 {
			return
		}
		p.applySideBranch(w, p1, sp, unresolved, depth)
	}
}

func (p place) applySideBranch(w *walk, p1, sp string, unresolved map[string]bool, depth int) {
	sw, ok := p.walkSideBranch(p1, sp, depth)
	if !ok {
		return
	}
	for id := range unresolved {
		t := w.times[id]
		if t == nil || len(t.Moves) == 0 {
			delete(unresolved, id)
			continue
		}
		last := t.Moves[len(t.Moves)-1]
		spItem := findSideItem(sw.last, w.last.Items[id])
		if spItem == nil || spItem.Status != last.Status {
			continue
		}
		if orig := originMove(sw.times[spItem.ID], last.Status); orig != nil {
			t.Moves[len(t.Moves)-1].Origin = cmp.Or(orig.Origin, orig.Commit)
			delete(unresolved, id)
		}
	}
}

func (p place) walkSideBranch(p1, sp string, depth int) (*walk, bool) {
	versions, whole, err := p.list(p1 + ".." + sp)
	if err != nil || !whole || len(versions) == 0 {
		return nil, false
	}
	baseModel, baseSums, ok := p.mergeBaseModel(p1, sp)
	if !ok {
		return nil, false
	}
	sw := &walk{times: make(map[string]*Times, len(baseModel.Items)), last: baseModel, sums: baseSums}
	for id := range baseModel.Items {
		sw.times[id] = &Times{}
	}
	err = readAll(p.git, versions, func(sv version, data []byte) {
		m, sums, parseErr := parse(data, sw.last, sw.sums)
		if parseErr != nil {
			return
		}
		sha, _, _ := strings.Cut(sv.blob, ":")
		smoved := sw.step(m, sv.at, sha)
		sw.sums = sums
		if len(sv.parents) > 1 && len(smoved) > 0 {
			p.resolveMergeMoves(sw, sv, smoved, depth+1)
		}
	})
	return sw, err == nil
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

func originMove(st *Times, status string) *Move {
	if st == nil {
		return nil
	}
	for i := len(st.Moves) - 1; i >= 0; i-- {
		if st.Moves[i].Status == status {
			return &st.Moves[i]
		}
	}
	return nil
}
