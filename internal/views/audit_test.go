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
	got := staleProofIDs(preset.V1, rows, dir)
	want := []string{"go-bad", "py-bad", "rs-bad", "js-bad", "js-sym-bad"}
	if !slices.Equal(got, want) {
		t.Fatalf("staleProofIDs = %v, want %v", got, want)
	}
}
