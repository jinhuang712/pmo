package engine

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

const (
	driftCacheFile    = "pmo-drift.json"
	driftCacheVersion = 3
)

type driftCache struct {
	Version    int    `json:"version"`
	Head       string `json:"head"`
	StoreMod   int64  `json:"store_mod"`
	StoreSize  int64  `json:"store_size"`
	IndexMod   int64  `json:"index_mod"`
	Count      int    `json:"count"`
	LastAt     int64  `json:"last_at"`
	WorkCount  int    `json:"work_count"`
	WorkLastAt int64  `json:"work_last_at"`
}

type headState int

const (
	headUnborn headState = iota
	headExact
	headFallback
)

type lagTarget struct {
	dir, gitDir, storeFile, headSHA string
	state                           headState
	x                               *index.Index
	p                               *preset.Preset
}

// storeLag reports both raw store lag behind HEAD and code commits since the last tracked work-item update.
func storeLag(dir, storeFile string, x *index.Index, p *preset.Preset) storeLagResult {
	gitDir := resolveGitDir(dir)
	if gitDir == "" {
		return storeLagResult{}
	}
	headSHA, state := fastHeadSHA(gitDir)
	if state == headUnborn {
		return storeLagResult{}
	}
	return measureStoreLag(lagTarget{dir: dir, gitDir: gitDir, storeFile: storeFile, headSHA: headSHA, state: state, x: x, p: p})
}

func measureStoreLag(t lagTarget) storeLagResult {
	storeMod, storeSize := fileStatKey(filepath.Join(t.dir, t.storeFile))
	indexMod, _ := fileStatKey(filepath.Join(t.gitDir, "index"))
	if t.state == headExact {
		if res, ok := readDriftCache(t.gitDir, t.headSHA, storeMod, storeSize, indexMod); ok {
			return res
		}
	}
	if !inGitRepo(t.dir) {
		return storeLagResult{}
	}
	headSHA := resolveHeadSHA(t.dir, t.headSHA)
	if headSHA == "" {
		return storeLagResult{}
	}
	tree, n, at := computeStoreLag(t.dir, t.storeFile)
	wn, wat := computeWorkLag(t.dir, t.storeFile, t.p, pmoManagedFiles(t.x, t.p, t.storeFile), tree)
	res := storeLagResult{CommitsBehind: n, LastUpdatedAt: at, WorkCommitsBehind: wn, WorkUpdatedAt: wat}
	// The fallback can refer to a different repository or index.
	if t.state != headExact {
		return res
	}
	writeDriftCache(t.gitDir, driftCache{
		Version: driftCacheVersion, Head: headSHA, StoreMod: storeMod, StoreSize: storeSize,
		IndexMod: indexMod, Count: n, LastAt: at, WorkCount: wn, WorkLastAt: wat,
	})
	return res
}

func resolveHeadSHA(dir, headSHA string) string {
	if headSHA != "" {
		return headSHA
	}
	out, err := gitCmd(dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

type storeTreeState int

const (
	treeClean storeTreeState = iota
	treeDirty
)

func computeStoreLag(dir, storeFile string) (tree storeTreeState, commitsBehind int, lastAt int64) {
	if st, err := gitCmd(dir, "status", "--porcelain", "--", storeFile).Output(); err == nil && strings.TrimSpace(string(st)) != "" {
		return treeDirty, 0, 0
	}
	last, err := gitCmd(dir, "log", "-n", "1", "--format=%H %ct", "--", storeFile).Output()
	fields := strings.Fields(strings.TrimSpace(string(last)))
	if err != nil || len(fields) == 0 {
		return treeClean, 0, 0
	}
	hash := fields[0]
	if len(fields) >= 2 {
		if t, parseErr := strconv.ParseInt(fields[1], 10, 64); parseErr == nil && t > 0 {
			lastAt = t
		}
	}
	cnt, err := gitCmd(dir, "rev-list", "--count", hash+"..HEAD").Output()
	if err != nil {
		return treeClean, 0, lastAt
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(cnt)))
	if err != nil || n < 0 {
		return treeClean, 0, lastAt
	}
	return treeClean, n, lastAt
}

func resolveGitDir(dir string) string {
	dotGit := filepath.Clean(filepath.Join(dir, ".git"))
	st, err := os.Stat(dotGit) // #nosec G703 -- dotGit is fixed inside the discovered store dir
	if err != nil {
		return ""
	}
	if st.IsDir() {
		return dotGit
	}
	data, err := os.ReadFile(dotGit) // #nosec G703
	if err != nil {
		return ""
	}
	target, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: ")
	if !ok {
		return ""
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(dir, target)
	}
	return filepath.Clean(target)
}

func fastHeadSHA(gitDir string) (string, headState) {
	if os.Getenv("GIT_DIR") != "" || os.Getenv("GIT_COMMON_DIR") != "" {
		return "", headFallback
	}
	data, err := os.ReadFile(filepath.Clean(filepath.Join(gitDir, "HEAD"))) // #nosec G703
	if err != nil {
		return "", headFallback
	}
	head := strings.TrimSpace(string(data))
	ref, isRef := strings.CutPrefix(head, "ref: ")
	if !isRef {
		return head, headExact
	}
	if !localBranchRef(gitDir, ref) {
		return "", headFallback
	}
	refPath := filepath.Clean(filepath.Join(gitDir, filepath.FromSlash(ref)))
	if b, err := os.ReadFile(refPath); err == nil { // #nosec G703
		if strings.HasPrefix(string(b), "ref:") {
			return "", headFallback
		}
		return strings.TrimSpace(string(b)), headExact
	} else if !os.IsNotExist(err) {
		return "", headFallback
	}
	if _, err := os.Stat(filepath.Clean(filepath.Join(gitDir, "packed-refs"))); os.IsNotExist(err) { // #nosec G703
		return "", headUnborn
	}
	return "", headFallback
}

// localBranchRef rules out malformed paths, alternate ref stores and
// shared refs in linked worktrees before consulting loose files.
func localBranchRef(gitDir, ref string) bool {
	if !strings.HasPrefix(ref, "refs/heads/") || !fs.ValidPath(ref) {
		return false
	}
	for _, name := range []string{"commondir", "reftable"} {
		if _, err := os.Stat(filepath.Join(gitDir, name)); !os.IsNotExist(err) {
			return false
		}
	}
	return true
}

func fileStatKey(p string) (modNano, size int64) {
	st, err := os.Stat(filepath.Clean(p)) // #nosec G703
	if err != nil {
		return 0, -1
	}
	return st.ModTime().UnixNano(), st.Size()
}

func readDriftCache(gitDir, head string, storeMod, storeSize, indexMod int64) (storeLagResult, bool) {
	data, err := os.ReadFile(filepath.Clean(filepath.Join(gitDir, driftCacheFile))) // #nosec G703
	if err != nil {
		return storeLagResult{}, false
	}
	var c driftCache
	if err := json.Unmarshal(data, &c); err != nil {
		return storeLagResult{}, false
	}
	if c.Version != driftCacheVersion || c.Head != head || c.StoreMod != storeMod || c.StoreSize != storeSize || c.IndexMod != indexMod {
		return storeLagResult{}, false
	}
	return storeLagResult{
		CommitsBehind:     c.Count,
		LastUpdatedAt:     c.LastAt,
		WorkCommitsBehind: c.WorkCount,
		WorkUpdatedAt:     c.WorkLastAt,
	}, true
}

func writeDriftCache(gitDir string, c driftCache) {
	data, err := json.Marshal(c)
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(gitDir, ".pmo-drift-*.tmp")
	if err != nil {
		return
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return
	}
	if err := os.Rename(name, filepath.Join(gitDir, driftCacheFile)); err != nil { // #nosec G703
		_ = os.Remove(name)
	}
}
