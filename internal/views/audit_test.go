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
	want := []string{"pmo.html", "scripts/build-release.sh", "internal/cli/read.go"}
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

// Where the history is not whole, or there is none, nothing tells an input from a deletion: a file it held is gone, and
// every other absent file is named as one it cannot place.
func TestAPartialHistoryCannotPlaceTheFilesItDidNotHold(t *testing.T) {
	dir := t.TempDir()
	rows := []index.Row{{ID: "rejected", Status: "verified", Proof: `refused Guides.md/index.md and "tmp/refused.md"`}}
	shallow := func([]string) (map[string]bool, bool) { return map[string]bool{"tmp/refused.md": true}, false }
	refs := staleProofRefs(preset.V1, rows, dir, shallow)
	if !slices.Equal(refs.goneRefs["rejected"], []string{"tmp/refused.md"}) || !slices.Equal(refs.unsureRefs["rejected"], []string{"Guides.md/index.md"}) {
		t.Errorf("shallow: gone %v, unsure %v", refs.goneRefs, refs.unsureRefs)
	}
	none := func([]string) (map[string]bool, bool) { return nil, false }
	for name, held := range map[string]Held{"no history": none, "none asked": nil} {
		refs := staleProofRefs(preset.V1, rows, dir, held)
		if len(refs.gone) > 0 || !slices.Equal(refs.unsureRefs["rejected"], []string{"Guides.md/index.md", "tmp/refused.md"}) {
			t.Errorf("%s: gone %v, unsure %v", name, refs.goneRefs, refs.unsureRefs)
		}
	}
	whole := func([]string) (map[string]bool, bool) { return map[string]bool{}, true }
	if refs := staleProofRefs(preset.V1, rows, dir, whole); len(refs.gone)+len(refs.unsure) > 0 {
		t.Errorf("a whole history that held neither: %+v", refs)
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
	others := staleProofRefs(preset.V1, rows, dir, held).goneRefs
	if len(calls) != 1 || slices.Contains(calls[0], "docs/here.md") {
		t.Errorf("calls: %v", calls)
	}
	if !slices.Equal(others["a"], []string{"docs/gone.md"}) || !slices.Equal(others["b"], []string{"docs/quoted.md", "widget.js/results.md"}) {
		t.Errorf("others: %v", others)
	}
}

func TestProofAtRootNeedsAFile(t *testing.T) {
	dir := t.TempDir()
	ps := newProofScanner(dir, heldOnly())
	if proofCovers("owner checked pmo.html", ps) {
		t.Fatal("a bare name that never existed cannot provide coverage")
	}
	writeAuditFile(t, dir, "pmo.html", "review")
	for _, proof := range []string{"owner checked pmo.html", "see ./pmo.html", "`pmo.html`"} {
		if !proofCovers(proof, ps) {
			t.Errorf("%s should cover the item", proof)
		}
	}
}

func TestPartialHistoryIgnoresBareNamesAndExistingDirsInUnsure(t *testing.T) {
	dir := t.TempDir()
	writeAuditFile(t, dir, "foo_test.go", "package foo\nfunc TestGoPass(t *testing.T) {}\n")
	writeAuditFile(t, dir, "folder.js/sample.md", "sample\n")
	writeAuditFile(t, dir, "sub/folder.js/sample.md", "sample\n")

	rows := []index.Row{
		{ID: "bare-and-test", Status: "verified", Proof: "TestGoPass; owner checked pmo.html, FORMAT.md, Node.js, folder.js, and sub/folder.js"},
		{ID: "bare-held", Status: "verified", Proof: "see record.md"},
		{ID: "explicit-absent", Status: "verified", Proof: "reviewed docs/result.md and Guides.md/index.md"},
	}
	partial := func([]string) (map[string]bool, bool) {
		return map[string]bool{"record.md": true}, false
	}
	for name, held := range map[string]Held{"shallow": partial, "nil": nil} {
		refs := staleProofRefs(preset.V1, rows, dir, held)
		if name == "shallow" && !slices.Equal(refs.goneRefs["bare-held"], []string{"record.md"}) {
			t.Errorf("%s goneRefs = %v, want bare-held:[record.md]", name, refs.goneRefs)
		}
		if len(refs.unsureRefs["bare-and-test"]) > 0 {
			t.Errorf("%s unsureRefs[bare-and-test] = %v, want empty", name, refs.unsureRefs["bare-and-test"])
		}
		if !slices.Equal(refs.unsureRefs["explicit-absent"], []string{"docs/result.md", "Guides.md/index.md"}) {
			t.Errorf("%s unsureRefs[explicit-absent] = %v", name, refs.unsureRefs["explicit-absent"])
		}
		if !proofCovers(rows[0].Proof, newProofScanner(dir, held)) {
			t.Errorf("%s: proofCovers returned false for existing Go test alongside bare filenames and dirs", name)
		}
	}
}
