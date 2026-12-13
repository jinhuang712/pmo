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

func TestProofFilePathsSkipsQuotedAndNestedUnderFile(t *testing.T) {
	proof := `refused Guides.md/index.md, README.md/sub/a.md, ("tmp/refused.md"), 'draft/nope.txt'; kept scripts/deleted.sh and ` + "`scripts/gone.sh`"
	got := proofFilePaths(proof)
	want := []string{"scripts/deleted.sh", "scripts/gone.sh"}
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
	got := staleProofIDs(preset.V1, rows, dir)
	want := []string{"go-bad", "py-bad", "rs-bad", "js-bad", "js-sym-bad", "backtick-bad"}
	if !slices.Equal(got, want) {
		t.Fatalf("staleProofIDs = %v, want %v", got, want)
	}
	rems := auditReminders(preset.V1, rows, dir)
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
