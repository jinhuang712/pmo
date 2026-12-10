package views

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

const defaultZombieDays = 14

var (
	goTestSymRe  = regexp.MustCompile(`\bTest[A-Z][A-Za-z0-9_]*\b`)
	goTestDeclRe = regexp.MustCompile(`^\s*func\s+(Test[A-Z][A-Za-z0-9_]*)\s*\(`)
)

var proofFileExts = map[string]bool{
	".go": true, ".sh": true, ".py": true, ".js": true, ".ts": true,
	".md": true, ".yml": true, ".yaml": true, ".json": true, ".txt": true,
	".pmo": true, ".html": true, ".css": true, ".sql": true,
}

func zombieDays() int {
	if raw := strings.TrimSpace(os.Getenv("PMO_ZOMBIE_DAYS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return n
		}
	}
	return defaultZombieDays
}

func auditReminders(p *preset.Preset, rows []index.Row, dir string, was past) []Reminder {
	var out []Reminder
	out = append(out, zombieReminders(rows, was)...)
	if ids := staleProofIDs(p, rows, dir); len(ids) > 0 {
		out = append(out, Reminder{Text: "proof names a test or file that was not found", IDs: ids})
	}
	return out
}

func zombieReminders(rows []index.Row, was past) []Reminder {
	var building, claimed []index.Row
	for _, r := range rows {
		switch r.Status {
		case stageStarted:
			building = append(building, r)
		case stageClaimed:
			claimed = append(claimed, r)
		}
	}
	if len(building) == 0 && len(claimed) == 0 {
		return nil
	}
	times := was.times()
	if len(times) == 0 {
		return nil
	}
	days := zombieDays()
	cutoff := time.Now().Add(-time.Duration(days) * hoursPerDay * time.Hour).Unix()
	var out []Reminder
	if ids := staleActiveIDs(building, times, cutoff); len(ids) > 0 {
		out = append(out, Reminder{Text: fmt.Sprintf("building item untouched for %d+ days", days), IDs: ids})
	}
	if ids := staleActiveIDs(claimed, times, cutoff); len(ids) > 0 {
		out = append(out, Reminder{Text: fmt.Sprintf("claimed item awaiting verification for %d+ days", days), IDs: ids})
	}
	return out
}

func staleActiveIDs(rows []index.Row, times map[string]*history.Times, cutoff int64) []string {
	var ids []string
	for _, r := range rows {
		if t := times[r.ID]; t != nil && t.Changed > 0 && t.Changed <= cutoff {
			ids = append(ids, r.ID)
		}
	}
	return ids
}

type proofScanner struct {
	dir  string
	once sync.Once
	has  bool
	syms map[string]bool
}

func (ps *proofScanner) tests() (map[string]bool, bool) {
	ps.once.Do(func() {
		ps.syms = map[string]bool{}
		ps.has = scanGoTestDir(ps.dir, ps.syms)
	})
	return ps.syms, ps.has
}

func scanGoTestDir(dir string, syms map[string]bool) bool {
	found := false
	_ = filepath.WalkDir(filepath.Clean(dir), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipAuditDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), "_test.go") {
			found = true
			scanGoTestFile(path, syms)
		}
		return nil
	})
	return found
}

func skipAuditDir(name string) bool {
	return name == ".git" || name == "vendor" || name == "node_modules" || name == "dist"
}

func scanGoTestFile(path string, syms map[string]bool) {
	f, err := os.Open(filepath.Clean(path)) // #nosec G703
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if m := goTestDeclRe.FindStringSubmatch(sc.Text()); m != nil {
			syms[m[1]] = true
		}
	}
}

func staleProofIDs(p *preset.Preset, rows []index.Row, dir string) []string {
	ps := &proofScanner{dir: dir}
	var bad []string
	for _, r := range rows {
		if r.Proof == "" || (r.Status != p.DoneStatus && r.Result == "") {
			continue
		}
		if proofMissingRef(r.Proof, dir, ps) {
			bad = append(bad, r.ID)
		}
	}
	return bad
}

func proofMissingRef(proof, dir string, ps *proofScanner) bool {
	return missingGoTest(proof, ps) || missingProofFile(proof, dir)
}

func missingGoTest(proof string, ps *proofScanner) bool {
	syms := goTestSymRe.FindAllString(proof, -1)
	if len(syms) == 0 {
		return false
	}
	known, has := ps.tests()
	if !has {
		return false
	}
	for _, s := range syms {
		if !known[s] {
			return true
		}
	}
	return false
}

func missingProofFile(proof, dir string) bool {
	for _, rel := range proofFilePaths(proof) {
		p := filepath.Clean(filepath.Join(dir, filepath.FromSlash(rel)))
		if _, err := os.Stat(p); os.IsNotExist(err) { // #nosec G703
			return true
		}
	}
	return false
}

func proofFilePaths(proof string) []string {
	var out []string
	for tok := range strings.FieldsSeq(proof) {
		tok = strings.TrimLeft(tok, "('\"`")
		tok = strings.TrimRight(tok, ".,;:)'\"`?!")
		tok = strings.TrimPrefix(tok, "./")
		if relPathCandidate(tok) {
			out = append(out, tok)
		}
	}
	return out
}

func relPathCandidate(tok string) bool {
	if !strings.Contains(tok, "/") || strings.Contains(tok, "://") {
		return false
	}
	if strings.HasPrefix(tok, "-") || strings.HasPrefix(tok, "/") || strings.Contains(tok, "..") {
		return false
	}
	if strings.ContainsAny(tok, "*?<>[]{}$") {
		return false
	}
	ext := strings.ToLower(filepath.Ext(tok))
	return proofFileExts[ext]
}
