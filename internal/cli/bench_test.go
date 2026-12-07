package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/jinhuang712/pmo/internal/synth"
)

// largeStore writes the synthetic store of a real project's size into a temp dir, and renders its docs once.
func largeStore(b *testing.B) string {
	b.Helper()
	dir := b.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "project.pmo"), synth.Store(synth.Large), 0o600); err != nil {
		b.Fatal(err)
	}
	run(b, dir, "render")
	return dir
}

func run(b *testing.B, dir string, args ...string) {
	b.Helper()
	var out, errb bytes.Buffer
	code := Run(append([]string{"-C", dir}, args...), Env{Stdin: bytes.NewReader(nil), Stdout: &out, Stderr: &errb})
	if code != 0 {
		b.Fatalf("pmo %v: exit %d: %s", args, code, errb.String())
	}
}

func BenchmarkReadLarge(b *testing.B) {
	dir := largeStore(b)
	b.ResetTimer()
	for range b.N {
		run(b, dir, "list")
	}
}

func BenchmarkWriteLarge(b *testing.B) {
	dir := largeStore(b)
	b.ResetTimer()
	for i := range b.N {
		run(b, dir, "set", "doc-0007", fmt.Sprintf("title=Renamed %d", i))
	}
}

func BenchmarkRenderCheckLarge(b *testing.B) {
	dir := largeStore(b)
	b.ResetTimer()
	for range b.N {
		run(b, dir, "render", "--check")
	}
}
