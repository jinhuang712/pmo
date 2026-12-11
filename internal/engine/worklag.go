package engine

import (
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/pack"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

type storeLagResult struct {
	CommitsBehind     int
	LastUpdatedAt     int64
	WorkCommitsBehind int
	WorkUpdatedAt     int64
}

type storeCommit struct {
	hash string
	at   int64
}

func pmoManagedFiles(x *index.Index, p *preset.Preset, storeFile string) map[string]bool {
	managed := map[string]bool{
		path.Clean(storeFile): true,
		".gitattributes":      true,
	}
	all, err := x.List(index.Filter{})
	if err != nil {
		return managed
	}
	modPaths := collectPathsAndModules(all, p, managed)
	for _, mp := range modPaths {
		for _, d := range p.Docs {
			managed[path.Clean(x.DocPath(d.File, mp))] = true
		}
	}
	return managed
}

func collectPathsAndModules(all []index.Row, p *preset.Preset, managed map[string]bool) []string {
	modPaths := []string{""}
	for _, r := range all {
		k, ok := p.Kind(r.Kind)
		if !ok || r.Path == "" {
			continue
		}
		if k.Role == preset.RoleModule {
			modPaths = append(modPaths, r.Path)
		} else if k.IsDocFile() {
			managed[path.Clean(r.Path)] = true
		}
	}
	return modPaths
}

func computeWorkLag(dir, storeFile string, p *preset.Preset, pmoFiles map[string]bool, tree storeTreeState) (int, int64) {
	curData, err := os.ReadFile(filepath.Clean(filepath.Join(dir, storeFile))) // #nosec G703
	if err != nil || !hasTrackedItem(curData, p) {
		return 0, 0
	}
	commits := storeCommitHistory(dir, storeFile)
	if len(commits) == 0 {
		return 0, 0
	}
	var workingCopy []byte
	if tree == treeDirty {
		workingCopy = curData
	}
	workHash, workAt := findLastWorkCommit(workScanReq{
		dir: dir, storeFile: storeFile, p: p, commits: commits, workingCopy: workingCopy,
	})
	if workHash == "" {
		return 0, 0
	}
	return countNonPMOCommits(dir, workHash, pmoFiles), workAt
}

type workScanReq struct {
	dir, storeFile string
	p              *preset.Preset
	commits        []storeCommit
	workingCopy    []byte // non-nil only when project.pmo has uncommitted edits
}

func storeCommitHistory(dir, storeFile string) []storeCommit {
	out, err := gitCmd(dir, "log", "--first-parent", "--format=%H %ct", "--", storeFile).Output()
	if err != nil {
		return nil
	}
	var commits []storeCommit
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) == 0 {
			continue
		}
		var at int64
		if len(fields) >= 2 {
			if sec, err := strconv.ParseInt(fields[1], 10, 64); err == nil && sec > 0 {
				at = sec
			}
		}
		commits = append(commits, storeCommit{hash: fields[0], at: at})
	}
	return commits
}

func findLastWorkCommit(req workScanReq) (string, int64) {
	blob, ok := gitShowBlob(req.dir, req.commits[0].hash, req.storeFile)
	if !ok {
		return "", 0
	}
	if req.workingCopy != nil && trackedItemsDiffer(blob, req.workingCopy, req.p) {
		return "", 0
	}
	for i := range req.commits {
		var older []byte
		if i+1 < len(req.commits) {
			older, ok = gitShowBlob(req.dir, req.commits[i+1].hash, req.storeFile)
			if !ok {
				return "", 0
			}
		}
		if trackedItemsDiffer(older, blob, req.p) {
			return req.commits[i].hash, req.commits[i].at
		}
		blob = older
	}
	return "", 0
}

func gitShowBlob(dir, hash, storeFile string) ([]byte, bool) {
	out, err := gitCmd(dir, "show", hash+":"+filepath.ToSlash(storeFile)).Output()
	if err != nil {
		return nil, false
	}
	return out, true
}

func countNonPMOCommits(dir, sinceHash string, pmoFiles map[string]bool) int {
	out, err := gitCmd(dir, "log", "--first-parent", "--relative", "--format=COMMIT:%H", "--name-only", sinceHash+"..HEAD").Output()
	if err != nil {
		return 0
	}
	count, counted := 0, false
	for raw := range strings.Lines(string(out)) {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "COMMIT:") {
			counted = false
			continue
		}
		if line == "" || counted {
			continue
		}
		if !pmoFiles[path.Clean(line)] {
			count++
			counted = true
		}
	}
	return count
}

func hasTrackedItem(data []byte, p *preset.Preset) bool {
	m := loadModelBytes(data)
	if m == nil {
		return false
	}
	for _, it := range m.Items {
		if isTrackedKind(p, it.Kind) {
			return true
		}
	}
	return false
}

func trackedItemsDiffer(prevData, curData []byte, p *preset.Preset) bool {
	if len(prevData) > 0 && store.IsPacked(prevData) && store.IsPacked(curData) {
		if diff, ok := packedTrackedDiffer(prevData, curData, p); ok {
			return diff
		}
	}
	prevM := loadModelBytes(prevData)
	curM := loadModelBytes(curData)
	if prevM == nil || curM == nil {
		return false
	}
	return modelsTrackedDiffer(prevM, curM, p)
}

func packedTrackedDiffer(prevData, curData []byte, p *preset.Preset) (bool, bool) {
	prevPack, curPack, ok := readPackedPair(prevData, curData)
	if !ok {
		return false, false
	}
	prevSums := packedSumMap(prevPack)
	curSums := packedSumMap(curPack)
	if anyPackedItemChanged(prevPack, curPack, prevSums, curSums, p) {
		return true, true
	}
	return anyPackedItemRemoved(prevPack, prevSums, curSums, p), true
}

func readPackedPair(prevData, curData []byte) (prevPack, curPack *pack.Pack, ok bool) {
	prevPack, err := pack.Read(prevData)
	if err != nil {
		return nil, nil, false
	}
	curPack, err = pack.Read(curData)
	if err != nil {
		return nil, nil, false
	}
	return prevPack, curPack, true
}

func anyPackedItemChanged(prevPack, curPack *pack.Pack, prevSums, curSums map[string]pack.Sum, p *preset.Preset) bool {
	for id, cs := range curSums {
		if ps, ok := prevSums[id]; ok && ps == cs {
			continue
		}
		if changedPackedItem(prevPack, curPack, id, p, prevSums) {
			return true
		}
	}
	return false
}

func anyPackedItemRemoved(prevPack *pack.Pack, prevSums, curSums map[string]pack.Sum, p *preset.Preset) bool {
	for id := range prevSums {
		if _, ok := curSums[id]; ok {
			continue
		}
		if it := unpackPackedItem(prevPack, id); it != nil && isTrackedKind(p, it.Kind) {
			return true
		}
	}
	return false
}

func packedSumMap(pk *pack.Pack) map[string]pack.Sum {
	entries := pk.Entries()
	out := make(map[string]pack.Sum, len(entries))
	for _, e := range entries {
		if e.ID != store.SettingsID {
			out[e.ID] = e.Sum
		}
	}
	return out
}

func changedPackedItem(prevPack, curPack *pack.Pack, id string, p *preset.Preset, prevSums map[string]pack.Sum) bool {
	curIt := unpackPackedItem(curPack, id)
	if curIt == nil || !isTrackedKind(p, curIt.Kind) {
		return false
	}
	if _, existed := prevSums[id]; !existed {
		return true
	}
	prevIt := unpackPackedItem(prevPack, id)
	return prevIt == nil || !history.SameItem(prevIt, curIt)
}

func loadModelBytes(data []byte) *store.Model {
	if len(data) == 0 {
		return store.New()
	}
	if !store.IsPacked(data) {
		m, err := store.Parse(data)
		if err != nil {
			return nil
		}
		return m
	}
	pk, err := pack.Read(data)
	if err != nil {
		return nil
	}
	m := store.New()
	for _, e := range pk.Entries() {
		if e.ID == store.SettingsID {
			continue
		}
		it := unpackPackedItem(pk, e.ID)
		if it == nil {
			return nil
		}
		m.Items[e.ID] = it
	}
	return m
}

func unpackPackedItem(pk *pack.Pack, id string) *store.Item {
	pi, _, err := pk.Item(id)
	if err != nil {
		return nil
	}
	it, err := store.ItemOfHead(pi.ID, pi.Head)
	if err != nil {
		return nil
	}
	it.Body = string(pi.Body)
	return it
}

func modelsTrackedDiffer(prevM, curM *store.Model, p *preset.Preset) bool {
	for id, curIt := range curM.Items {
		if !isTrackedKind(p, curIt.Kind) {
			continue
		}
		if prevIt := prevM.Items[id]; prevIt == nil || !history.SameItem(prevIt, curIt) {
			return true
		}
	}
	for id, prevIt := range prevM.Items {
		if isTrackedKind(p, prevIt.Kind) && curM.Items[id] == nil {
			return true
		}
	}
	return false
}

func isTrackedKind(p *preset.Preset, kind string) bool {
	k, ok := p.Kind(kind)
	return ok && k.IsTracked()
}
