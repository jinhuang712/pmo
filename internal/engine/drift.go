package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	defaultDriftCommits = 5
	driftCacheFile      = "pmo-drift.json"
	driftCacheVersion   = 1
)

type driftCache struct {
	Version   int    `json:"version"`
	Head      string `json:"head"`
	StoreMod  int64  `json:"store_mod"`
	StoreSize int64  `json:"store_size"`
	IndexMod  int64  `json:"index_mod"`
	Count     int    `json:"count"`
}

func driftThreshold() int {
	if raw := strings.TrimSpace(os.Getenv("PMO_DRIFT_COMMITS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return n
		}
	}
	return defaultDriftCommits
}

type headState int

const (
	headUnborn headState = iota
	headExact
	headFallback
)

// codeCommitsSinceStore reports how many commits landed since storeFile was last committed.
// Outside git, before the store's first commit, or while storeFile has uncommitted edits it returns 0, false.
func codeCommitsSinceStore(dir, storeFile string) (int, bool) {
	gitDir := resolveGitDir(dir)
	if gitDir == "" {
		return 0, false
	}
	headSHA, state := fastHeadSHA(gitDir)
	if state == headUnborn {
		return 0, false
	}
	count := measureDrift(dir, gitDir, storeFile, headSHA, state)
	if count < driftThreshold() {
		return 0, false
	}
	return count, true
}

func measureDrift(dir, gitDir, storeFile, headSHA string, state headState) int {
	storeMod, storeSize := fileStatKey(filepath.Join(dir, storeFile))
	indexMod, _ := fileStatKey(filepath.Join(gitDir, "index"))
	if state == headExact {
		if n, ok := readDriftCache(gitDir, headSHA, storeMod, storeSize, indexMod); ok {
			return n
		}
	}
	if !inGitRepo(dir) {
		return 0
	}
	if headSHA == "" {
		out, err := gitCmd(dir, "rev-parse", "HEAD").Output()
		if err != nil {
			return 0
		}
		headSHA = strings.TrimSpace(string(out))
	}
	n := computeGitDrift(dir, storeFile)
	writeDriftCache(gitDir, driftCache{
		Version:   driftCacheVersion,
		Head:      headSHA,
		StoreMod:  storeMod,
		StoreSize: storeSize,
		IndexMod:  indexMod,
		Count:     n,
	})
	return n
}

func computeGitDrift(dir, storeFile string) int {
	if st, err := gitCmd(dir, "status", "--porcelain", "--", storeFile).Output(); err == nil && strings.TrimSpace(string(st)) != "" {
		return 0
	}
	last, err := gitCmd(dir, "log", "-n", "1", "--format=%H", "--", storeFile).Output()
	hash := strings.TrimSpace(string(last))
	if err != nil || hash == "" {
		return 0
	}
	cnt, err := gitCmd(dir, "rev-list", "--count", hash+"..HEAD").Output()
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(cnt)))
	if err != nil || n < 0 {
		return 0
	}
	return n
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
	data, err := os.ReadFile(filepath.Clean(filepath.Join(gitDir, "HEAD"))) // #nosec G703
	if err != nil {
		return "", headFallback
	}
	head := strings.TrimSpace(string(data))
	ref, isRef := strings.CutPrefix(head, "ref: ")
	if !isRef {
		return head, headExact
	}
	refPath := filepath.Clean(filepath.Join(gitDir, filepath.FromSlash(ref)))
	if b, err := os.ReadFile(refPath); err == nil { // #nosec G703
		return strings.TrimSpace(string(b)), headExact
	}
	if _, err := os.Stat(filepath.Clean(filepath.Join(gitDir, "packed-refs"))); os.IsNotExist(err) { // #nosec G703
		return "", headUnborn
	}
	return "", headFallback
}

func fileStatKey(p string) (modNano, size int64) {
	st, err := os.Stat(filepath.Clean(p)) // #nosec G703
	if err != nil {
		return 0, -1
	}
	return st.ModTime().UnixNano(), st.Size()
}

func readDriftCache(gitDir, head string, storeMod, storeSize, indexMod int64) (int, bool) {
	data, err := os.ReadFile(filepath.Clean(filepath.Join(gitDir, driftCacheFile))) // #nosec G703
	if err != nil {
		return 0, false
	}
	var c driftCache
	if err := json.Unmarshal(data, &c); err != nil {
		return 0, false
	}
	if c.Version != driftCacheVersion || c.Head != head || c.StoreMod != storeMod || c.StoreSize != storeSize || c.IndexMod != indexMod {
		return 0, false
	}
	return c.Count, true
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
