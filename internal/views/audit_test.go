package views

import (
	"slices"
	"testing"
)

func TestProofFilePathsIgnoresProseAndDirs(t *testing.T) {
	proof := "go test ./internal/e2e/ and owner checked pmo.html; see https://example.com/a.go, scripts/build-release.sh, ./internal/cli/read.go, and docs/*.md"
	got := proofFilePaths(proof)
	want := []string{"scripts/build-release.sh", "internal/cli/read.go"}
	if !slices.Equal(got, want) {
		t.Fatalf("proofFilePaths = %v, want %v", got, want)
	}
}
