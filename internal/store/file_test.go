package store

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

// A write removes the temp files that killed writes of the same file left, and leaves the temp file of a write that
// still runs, the temp files of other files, and a name that it cannot read a process from.
func TestAWriteRemovesTheTempFilesOfKilledWrites(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	gone := exec.CommandContext(t.Context(), "true")
	if err := gone.Run(); err != nil {
		t.Skip("no command `true` to take the ID of an ended process from")
	}
	dead, live := strconv.Itoa(gone.Process.Pid), strconv.Itoa(os.Getpid())
	left := []string{".project.pmo.tmp-" + dead + "-1", ".project.pmo.tmp-" + dead + "-22"}
	kept := []string{".project.pmo.tmp-" + live + "-1", ".OTHER.md.tmp-" + dead + "-1", ".project.pmo.tmp-x-1", ".project.pmo.tmp123"}
	for _, name := range append(left, kept...) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("part"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, FileName)
	if err := WriteAtomic(path, []byte("pmo 1\n")); err != nil {
		t.Fatal(err)
	}
	for _, name := range left {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s is still there", name)
		}
	}
	for _, name := range kept {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s is gone: %v", name, err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != len(kept)+1 {
		t.Errorf("the folder holds %d files, want the store and the %d that stay: %v", len(entries), len(kept), err)
	}
}
