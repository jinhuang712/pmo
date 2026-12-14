package views

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

func TestProofFilePathsIgnoresProseAndDirs(t *testing.T) {
	proof := "go test ./internal/e2e/ and owner checked pmo.html; see https://example.com/a.go, scripts/build-release.sh, ./internal/cli/read.go, and docs/*.md"
	got := proofFilePaths(proof)
	want := []string{"scripts/build-release.sh", "internal/cli/read.go"}
	if !slices.Equal(got, want) {
		t.Fatalf("proofFilePaths = %v, want %v", got, want)
	}
}

// A quoted path and one under a folder with a file-like name are paths like any other: an older proof quotes the files
// it names, and a real folder may be called widget.js. Whether one is evidence is for the history to say.
func TestProofFilePathsReadsQuotedAndNestedPaths(t *testing.T) {
	proof := `refused Guides.md/index.md, README.md/sub/a.md, ("tmp/refused.md"), 'draft/nope.txt'; kept scripts/deleted.sh and ` + "`scripts/gone.sh`"
	got := proofFilePaths(proof)
	want := []string{"Guides.md/index.md", "README.md/sub/a.md", "tmp/refused.md", "draft/nope.txt", "scripts/deleted.sh", "scripts/gone.sh"}
	if !slices.Equal(got, want) {
		t.Fatalf("proofFilePaths = %v, want %v", got, want)
	}
}

func writeAuditFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCrossLanguageProofAudit(t *testing.T) {
	dir := t.TempDir()
	writeAuditFile(t, dir, "foo_test.go", "package foo\nfunc TestGoPass(t *testing.T) {}\n")
	writeAuditFile(t, dir, "tests/test_auth.py", "def test_login():\n    pass\nclass TestSession:\n    pass\n")
	writeAuditFile(t, dir, "src/parser.rs", "#[test]\nfn parse_header() {}\n#[tokio::test]\nasync fn test_async_stream() {}\n")
	writeAuditFile(t, dir, "web/app.test.ts", "export function testRenderList() {}\n")
	writeAuditFile(t, dir, "web/testRenderList.test.ts", "export function testExtra() {}\n")

	rows := []index.Row{
		{ID: "go-ok", Status: "verified", Proof: "go test -run TestGoPass"},
		{ID: "py-ok", Status: "verified", Proof: "pytest tests/test_auth.py -k 'test_login or TestSession'"},
		{ID: "py-node-ok", Status: "verified", Proof: "pytest tests/test_auth.py::TestSession::test_login"},
		{ID: "rs-ok", Status: "verified", Proof: "cargo test parse_header && cargo test test_async_stream"},
		{ID: "js-ok", Status: "verified", Proof: "vitest run web/app.test.ts -t testRenderList && vitest run web/testRenderList.test.ts"},
		{ID: "prose-ok", Status: "verified", Proof: "cargo test ran clean; owner reviewed manually"},
		{ID: "go-bad", Status: "verified", Proof: "TestGoGone"},
		{ID: "py-bad", Status: "verified", Proof: "pytest test_missing_case"},
		{ID: "rs-bad", Status: "verified", Proof: "cargo test missing_header"},
		{ID: "js-bad", Status: "verified", Proof: "vitest run web/gone.spec.tsx"},
		{ID: "js-sym-bad", Status: "verified", Proof: "testMissingFlow"},
	}
	rows = append(rows,
		index.Row{ID: "rejected-ok", Status: "verified", Proof: `refused Guides.md/index.md and "tmp/refused.md" and 'draft/nope.txt'`},
		index.Row{ID: "backtick-bad", Status: "verified", Proof: "ran `scripts/gone.sh`"},
	)
	// The history held the two files that went missing, and never the inputs the rejected proof speaks of.
	held := heldOnly("web/gone.spec.tsx", "scripts/gone.sh")
	got := staleProofIDs(preset.V1, rows, dir, held)
	want := []string{"go-bad", "py-bad", "rs-bad", "js-bad", "js-sym-bad", "backtick-bad"}
	if !slices.Equal(got, want) {
		t.Fatalf("staleProofIDs = %v, want %v", got, want)
	}
	rems := auditReminders(preset.V1, rows, dir, held)
	if len(rems) != 1 {
		t.Fatalf("auditReminders count = %d, want 1", len(rems))
	}
	wantOthers := map[string][]string{
		"go-bad":       {"TestGoGone"},
		"py-bad":       {"test_missing_case"},
		"rs-bad":       {"missing_header"},
		"js-bad":       {"web/gone.spec.tsx"},
		"js-sym-bad":   {"testMissingFlow"},
		"backtick-bad": {"scripts/gone.sh"},
	}
	for id, wantRefs := range wantOthers {
		if !slices.Equal(rems[0].Others[id], wantRefs) {
			t.Errorf("Others[%q] = %v, want %v", id, rems[0].Others[id], wantRefs)
		}
	}
}

// heldOnly is a history that held the paths given, and no other.
func heldOnly(paths ...string) Held {
	return func(asked []string) (map[string]bool, bool) {
		out := map[string]bool{}
		for _, p := range asked {
			out[p] = slices.Contains(paths, p)
		}
		return out, true
	}
}

// Where there is no history to ask, nothing tells an input from a deletion, and every absent file is named.
func TestWithNoHistoryEveryAbsentFileIsNamed(t *testing.T) {
	dir := t.TempDir()
	rows := []index.Row{{ID: "rejected", Status: "verified", Proof: `refused Guides.md/index.md and "tmp/refused.md"`}}
	none := func([]string) (map[string]bool, bool) { return nil, false }
	_, others := staleProofRefs(preset.V1, rows, dir, none)
	if want := []string{"Guides.md/index.md", "tmp/refused.md"}; !slices.Equal(others["rejected"], want) {
		t.Errorf("no history: %v, want %v", others["rejected"], want)
	}
	if _, others := staleProofRefs(preset.V1, rows, dir, nil); len(others["rejected"]) != 2 {
		t.Errorf("no history asked: %v", others["rejected"])
	}
}

// The history is asked once for every proof of a store, and a file that is present is never asked about.
func TestTheHistoryIsAskedOnceForAllProofs(t *testing.T) {
	dir := t.TempDir()
	writeAuditFile(t, dir, "docs/here.md", "here\n")
	rows := []index.Row{
		{ID: "a", Status: "verified", Proof: "reviewed docs/here.md and docs/gone.md"},
		{ID: "b", Status: "verified", Proof: `reviewed "docs/quoted.md" and widget.js/results.md`},
	}
	var calls [][]string
	held := func(paths []string) (map[string]bool, bool) {
		calls = append(calls, paths)
		return heldOnly("docs/gone.md", "docs/quoted.md", "widget.js/results.md")(paths)
	}
	_, others := staleProofRefs(preset.V1, rows, dir, held)
	if len(calls) != 1 || slices.Contains(calls[0], "docs/here.md") {
		t.Errorf("calls: %v", calls)
	}
	if !slices.Equal(others["a"], []string{"docs/gone.md"}) || !slices.Equal(others["b"], []string{"docs/quoted.md", "widget.js/results.md"}) {
		t.Errorf("others: %v", others)
	}
}
