package views

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"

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

// Held tells which of the paths, relative to the folder of the project, its history has ever held, and whether that
// history is whole, so that a path it does not hold was never committed. A proof may name a path that was never meant to
// exist, such as the rejected input of a failed write: only a file that existed once is evidence that can go missing.
// Its spelling cannot tell the two apart, since a real folder may be called widget.js and an older proof quotes the
// files it names.
type Held func(paths []string) (held map[string]bool, whole bool)

// Folder is the folder of the project, where the files of the items and the tests and files that a proof names lie,
// with what its history held.
type Folder struct {
	Dir  string
	Held Held
}

// startAudit audits the proofs while the caller goes on, and gives a function that waits for what it found, to be
// called once. The audit reads the files of the project and asks git which of them it held, and the other checks wait
// for git as well, so the two take the time of one.
func startAudit(p *preset.Preset, rows []index.Row, dir string, held Held) func() []Reminder {
	found := make(chan []Reminder, 1)
	go func() { found <- auditReminders(p, rows, dir, held) }()
	return func() []Reminder { return <-found }
}

func auditReminders(p *preset.Preset, rows []index.Row, dir string, held Held) []Reminder {
	refs := staleProofRefs(p, rows, dir, held)
	var out []Reminder
	if len(refs.gone) > 0 {
		out = append(out, Reminder{proofRef: true, Text: "proof names a test or file that was not found", IDs: refs.gone, Others: refs.goneRefs})
	}
	if len(refs.unsure) > 0 {
		out = append(out, Reminder{proofRef: true, Text: "proof names an absent file, and git here cannot tell whether it was ever committed", IDs: refs.unsure, Others: refs.unsureRefs})
	}
	return out
}

// proofRefs are the items whose proof names a test or a file that is gone, and those whose proof names an absent file
// that the history here cannot tell from an input, as in a shallow clone; each with the references it names.
type proofRefs struct {
	gone, unsure         []string
	goneRefs, unsureRefs map[string][]string
}

type proofScanner struct {
	dir     string
	once    sync.Once
	catalog proofCatalog
	held    Held
	// known says for each path asked of the history whether it held it; partial is set once the history that answered is
	// not whole, or there is none, so that a path it does not hold may still have been committed.
	known   map[string]bool
	partial bool
}

func newProofScanner(dir string, held Held) *proofScanner {
	return &proofScanner{dir: dir, held: held, known: map[string]bool{}}
}

// ask asks the history in one call about the paths it was not asked about yet.
func (ps *proofScanner) ask(paths []string) {
	var fresh []string
	for _, p := range paths {
		if _, asked := ps.known[p]; !asked && !slices.Contains(fresh, p) {
			fresh = append(fresh, p)
		}
	}
	if len(fresh) == 0 {
		return
	}
	if ps.held == nil {
		ps.partial = true
		return
	}
	held, whole := ps.held(fresh)
	ps.partial = ps.partial || !whole
	for _, p := range fresh {
		ps.known[p] = held[p]
	}
}

// prefetch asks the history about every missing file that the proofs name, so that a store of many proofs costs one call.
func (ps *proofScanner) prefetch(rows []index.Row) {
	var missing []string
	for _, r := range rows {
		if r.Proof != "" {
			sf := proofFiles(r.Proof, ps.dir)
			missing = append(missing, sf.absent...)
		}
	}
	ps.ask(missing)
}

type scannedProofFiles struct {
	absent         []string
	explicitAbsent map[string]bool
	evidence       bool
}

// missingFiles are the files a proof names that are gone, absent from the folder and held by its history once, and the
// absent explicit paths that a history which is not whole cannot place: an input and a deletion look alike there.
func (ps *proofScanner) missingFiles(sf scannedProofFiles) (gone, unsure []string) {
	ps.ask(sf.absent)
	for _, p := range sf.absent {
		switch {
		case ps.known[p]:
			gone = append(gone, p)
		case ps.partial && sf.explicitAbsent[p]:
			unsure = append(unsure, p)
		}
	}
	return gone, unsure
}

func (ps *proofScanner) tests() proofCatalog {
	ps.once.Do(func() {
		ps.catalog = collectProofCatalog(ps.dir)
	})
	return ps.catalog
}

func staleProofIDs(p *preset.Preset, rows []index.Row, dir string, held Held) []string {
	return staleProofRefs(p, rows, dir, held).gone
}

func staleProofRefs(p *preset.Preset, rows []index.Row, dir string, held Held) proofRefs {
	ps := newProofScanner(dir, held)
	ps.prefetch(rows)
	out := proofRefs{goneRefs: map[string][]string{}, unsureRefs: map[string][]string{}}
	for _, r := range rows {
		if r.Proof == "" || (r.Status != p.DoneStatus && r.Result == "") {
			continue
		}
		gone, unsure := proofMissingRefs(r.Proof, ps)
		if len(gone) > 0 {
			out.gone = append(out.gone, r.ID)
			out.goneRefs[r.ID] = gone
		}
		if len(unsure) > 0 {
			out.unsure = append(out.unsure, r.ID)
			out.unsureRefs[r.ID] = unsure
		}
	}
	return out
}

// proofMissingRefs are the tests and files a proof names that are gone, and the absent files the history cannot place.
func proofMissingRefs(proof string, ps *proofScanner) (gone, unsure []string) {
	files, unsure := ps.missingFiles(proofFiles(proof, ps.dir))
	return append(missingTestSymbols(proof, ps), files...), unsure
}

// proofFiles collects missing candidates for the batched history lookup.
// A directory with a file suffix might have replaced a file. Only a past
// exact file name counts, never the files beneath it. A bare word such as
// "pmo.html" alone is not evidence unless the file exists at the root.
func proofFiles(proof, dir string) scannedProofFiles {
	var out scannedProofFiles
	seen := map[string]bool{}
	for _, rel := range proofFilePaths(proof) {
		if seen[rel] {
			continue
		}
		seen[rel] = true
		addProofFile(dir, rel, &out)
	}
	return out
}

func addProofFile(dir, rel string, out *scannedProofFiles) {
	p := filepath.Clean(filepath.Join(dir, filepath.FromSlash(rel)))
	fi, err := os.Stat(p) // #nosec G703: check only candidates inside the project
	switch {
	case err == nil && !fi.IsDir():
		out.evidence = true
	case err == nil:
		out.absent = append(out.absent, rel)
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
		out.absent = append(out.absent, rel)
		// An explicit relative path can also be a rejected input.
		if strings.Contains(rel, "/") {
			out.evidence = true
			if out.explicitAbsent == nil {
				out.explicitAbsent = map[string]bool{}
			}
			out.explicitAbsent[rel] = true
		}
	}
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
	if strings.Contains(tok, "://") || (!strings.Contains(tok, "/") && strings.ContainsAny(tok, ":@=")) {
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
