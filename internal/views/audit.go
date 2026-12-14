package views

import (
	"os"
	"path/filepath"
	"slices"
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

// Held tells which of the paths, relative to the folder of the project, its history has ever held, and whether there is
// a history to ask. A proof may name a path that was never meant to exist, such as the rejected input of a failed
// write: only a file that existed once is evidence that can go missing. Its spelling cannot tell the two apart, since
// a real folder may be called widget.js and an older proof quotes the files it names.
type Held func(paths []string) (held map[string]bool, ok bool)

// Folder is the folder of the project, where the files of the items and the tests and files that a proof names lie,
// with what its history held.
type Folder struct {
	Dir  string
	Held Held
}

func auditReminders(p *preset.Preset, rows []index.Row, dir string, held Held) []Reminder {
	if ids, others := staleProofRefs(p, rows, dir, held); len(ids) > 0 {
		return []Reminder{{Text: "proof names a test or file that was not found", IDs: ids, Others: others}}
	}
	return nil
}

type proofScanner struct {
	dir     string
	once    sync.Once
	catalog proofCatalog
	held    Held
	// known says for each path asked of the history whether it held it; noHistory is set once the history cannot answer.
	known     map[string]bool
	noHistory bool
}

func newProofScanner(dir string, held Held) *proofScanner {
	return &proofScanner{dir: dir, held: held, known: map[string]bool{}}
}

// ask asks the history in one call about the paths it was not asked about yet.
func (ps *proofScanner) ask(paths []string) {
	if ps.held == nil || ps.noHistory {
		return
	}
	var fresh []string
	for _, p := range paths {
		if _, asked := ps.known[p]; !asked && !slices.Contains(fresh, p) {
			fresh = append(fresh, p)
		}
	}
	if len(fresh) == 0 {
		return
	}
	held, ok := ps.held(fresh)
	if !ok {
		ps.noHistory = true
		return
	}
	for _, p := range fresh {
		ps.known[p] = held[p]
	}
}

// prefetch asks the history about every missing file that the proofs name, so that a store of many proofs costs one call.
func (ps *proofScanner) prefetch(rows []index.Row) {
	var missing []string
	for _, r := range rows {
		if r.Proof != "" {
			missing = append(missing, absentFiles(r.Proof, ps.dir)...)
		}
	}
	ps.ask(missing)
}

// missingFiles are the files a proof names that are gone: absent from the folder and held by its history once. Outside
// a history every absent file counts, as nothing tells an input from a deletion there.
func (ps *proofScanner) missingFiles(proof string) []string {
	absent := absentFiles(proof, ps.dir)
	ps.ask(absent)
	if ps.held == nil || ps.noHistory {
		return absent
	}
	return slices.DeleteFunc(absent, func(p string) bool { return !ps.known[p] })
}

func (ps *proofScanner) tests() proofCatalog {
	ps.once.Do(func() {
		ps.catalog = collectProofCatalog(ps.dir)
	})
	return ps.catalog
}

func staleProofIDs(p *preset.Preset, rows []index.Row, dir string, held Held) []string {
	ids, _ := staleProofRefs(p, rows, dir, held)
	return ids
}

func staleProofRefs(p *preset.Preset, rows []index.Row, dir string, held Held) ([]string, map[string][]string) {
	ps := newProofScanner(dir, held)
	ps.prefetch(rows)
	var bad []string
	others := map[string][]string{}
	for _, r := range rows {
		if r.Proof == "" || (r.Status != p.DoneStatus && r.Result == "") {
			continue
		}
		if refs := proofMissingRefs(r.Proof, ps); len(refs) > 0 {
			bad = append(bad, r.ID)
			others[r.ID] = refs
		}
	}
	return bad, others
}

func proofMissingRefs(proof string, ps *proofScanner) []string {
	refs := missingTestSymbols(proof, ps)
	return append(refs, ps.missingFiles(proof)...)
}

func proofMissingRef(proof string, ps *proofScanner) bool {
	return len(proofMissingRefs(proof, ps)) > 0
}

// absentFiles are the files a proof names that are not in the folder, whether or not they ever were.
func absentFiles(proof, dir string) []string {
	var missing []string
	seen := map[string]bool{}
	for _, rel := range proofFilePaths(proof) {
		if seen[rel] {
			continue
		}
		p := filepath.Clean(filepath.Join(dir, filepath.FromSlash(rel)))
		if _, err := os.Stat(p); os.IsNotExist(err) { // #nosec G703
			seen[rel] = true
			missing = append(missing, rel)
		}
	}
	return missing
}

func proofFilePaths(proof string) []string {
	var out []string
	for tok := range strings.FieldsSeq(proof) {
		tok = strings.TrimLeft(tok, "(")
		tok = strings.TrimRight(tok, ".,;:)?!")
		tok = strings.Trim(tok, "'\"`")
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
