package testutil

import (
	"os"
	"testing"
)

// BenchRepo is the repository that PMO_BENCH_REPO names, a real project whose store the benchmarks measure. It is
// read through git only and never written to, and nothing of its content goes into this repository. A test that
// needs it is skipped when the variable is not set.
func BenchRepo(t testing.TB) string {
	t.Helper()
	dir := os.Getenv("PMO_BENCH_REPO")
	if dir == "" {
		t.Skip("PMO_BENCH_REPO is not set")
	}
	return dir
}
