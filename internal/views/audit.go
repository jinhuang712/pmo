package views

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

var proofFileExts = map[string]bool{
	".go": true, ".py": true, ".rs": true, ".js": true, ".ts": true,
	".jsx": true, ".tsx": true, ".mjs": true, ".cjs": true,
	".java": true, ".kt": true, ".kts": true, ".rb": true, ".php": true,
	".c": true, ".cc": true, ".cpp": true, ".h": true, ".hpp": true,
	".cs": true, ".swift": true, ".scala": true, ".ex": true, ".exs": true,
	".dart": true, ".lua": true, ".zig": true,
	".sh": true, ".md": true, ".yml": true, ".yaml": true, ".json": true,
	".toml": true, ".xml": true, ".txt": true, ".pmo": true,
	".html": true, ".css": true, ".sql": true,
}

func auditReminders(p *preset.Preset, rows []index.Row, dir string) []Reminder {
	if ids := staleProofIDs(p, rows, dir); len(ids) > 0 {
		return []Reminder{{Text: "proof names a test or file that was not found", IDs: ids}}
	}
	return nil
}

type proofScanner struct {
	dir     string
	once    sync.Once
	catalog proofCatalog
}

func (ps *proofScanner) tests() proofCatalog {
	ps.once.Do(func() {
		ps.catalog = collectProofCatalog(ps.dir)
	})
	return ps.catalog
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
	return missingTestSymbol(proof, ps) || missingProofFile(proof, dir)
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
		if filePart, _, hasNode := strings.Cut(tok, "::"); hasNode && !strings.Contains(tok, "://") {
			tok = filePart
		}
		tok = strings.TrimPrefix(tok, "./")
		if relPathCandidate(tok) {
			out = append(out, tok)
		}
	}
	return out
}

// leavesRepo reports whether a path in a proof lies outside the repository, where no file can be checked from it, as a
// web address cannot: one under the home folder (~/), one from the root, or one that climbs out with "..".
func leavesRepo(tok string) bool {
	return strings.HasPrefix(tok, "~") || strings.HasPrefix(tok, "/") || strings.Contains(tok, "..")
}

func relPathCandidate(tok string) bool {
	if !strings.Contains(tok, "/") || strings.Contains(tok, "://") {
		return false
	}
	if strings.HasPrefix(tok, "-") || leavesRepo(tok) {
		return false
	}
	if strings.ContainsAny(tok, "*?<>[]{}$") {
		return false
	}
	ext := strings.ToLower(filepath.Ext(tok))
	return proofFileExts[ext]
}
