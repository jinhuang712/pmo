package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const mib = 1 << 20

// sparse makes a file of the size in the folder of the project. It holds no bytes on disk, so a file over a limit costs the
// test nothing.
func (p *project) sparse(name string, size int64) string {
	p.t.Helper()
	path := filepath.Join(p.dir, name)
	f, err := os.Create(filepath.Clean(path))
	if err != nil {
		p.t.Fatal(err)
	}
	if err := f.Truncate(size); err != nil {
		p.t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		p.t.Fatal(err)
	}
	return path
}

// wantTooLarge checks a refusal of an input over its limit: exit 2, code usage, and a message that says the limit.
func wantTooLarge(t *testing.T, r result, limit string) {
	t.Helper()
	if r.code != 2 || !strings.Contains(r.err, "is larger than "+limit) {
		t.Errorf("want exit 2 and a message with the limit %q, got %+v", limit, r)
	}
}

// A text that is over the limit is refused from every place it can come from, and nothing is written.
func TestATextOverItsLimitIsRefusedAndNothingIsWritten(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	big := p.sparse("huge.txt", 16*mib+1)
	wantTooLarge(t, p.pmo("add", "doc", "Big", "--body", "@"+big), "16 MiB")
	wantTooLarge(t, p.pmoIn(strings.Repeat("x", 16*mib+1), "add", "doc", "Big", "--body", "-"), "16 MiB")
	p.pmoInOK("text", "add", "design", "Rule", "--id", "rule", "--body", "-")
	before := p.read("project.pmo")
	wantTooLarge(t, p.pmo("edit", "rule", "--old", "@"+big, "--new", "y"), "16 MiB")
	wantTooLarge(t, p.pmoIn(strings.Repeat("x", 16*mib+1), "edit", "rule", "--old", "-", "--new", "y"), "16 MiB")
	if p.read("project.pmo") != before {
		t.Error("the store changed after a text that was refused")
	}

	r := p.pmo("--json", "add", "doc", "Big", "--body", "@"+big)
	if !strings.Contains(r.err, `"code":"usage"`) || !strings.Contains(r.err, `"exit":2`) {
		t.Errorf("--json: %+v", r)
	}
}

// A text exactly at the limit is read.
func TestATextAtItsLimitIsRead(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(strings.Repeat("x", 16*mib), "add", "design", "Rule", "--id", "rule", "--body", "-")
}

// A source that never ends is stopped at the limit, and does not fill the memory.
func TestASourceThatNeverEndsIsStopped(t *testing.T) {
	t.Parallel()
	if _, err := os.Stat("/dev/zero"); err != nil {
		t.Skip("no /dev/zero on this machine")
	}
	p := newProject(t)
	wantTooLarge(t, p.pmo("add", "doc", "Zero", "--body", "@/dev/zero"), "16 MiB")
}

// A file outside the repository is read: an agent passes a scratch file from a folder of its own.
func TestAFileOutsideTheRepositoryIsReadForABody(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	scratch := filepath.Join(t.TempDir(), "body.md")
	if err := os.WriteFile(scratch, []byte("from outside\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.pmoOK("add", "design", "Rule", "--id", "rule", "--body", "@"+scratch)
	if got := p.pmoOK("show", "rule"); !strings.Contains(got, "from outside") {
		t.Errorf("the body was not read:\n%s", got)
	}
}

func TestAnImportOverItsLimitIsRefused(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.sparse("BIG.md", 16*mib+1)
	wantTooLarge(t, p.pmo("import", "BIG.md"), "16 MiB")
	if got := p.pmoOK("list", "--json"); strings.Contains(got, "big") {
		t.Errorf("an item was made from the file that was refused:\n%s", got)
	}
}

func TestAReplaceOverItsLimitIsRefused(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	before := p.read("project.pmo")
	other := p.sparse("other.pmo", 256*mib+1)
	wantTooLarge(t, p.pmo("replace", other), "256 MiB")
	wantTooLarge(t, p.pmo("text", other), "256 MiB")
	if p.read("project.pmo") != before {
		t.Error("the store changed after a refused replace")
	}
}

func TestABatchOverItsLimitIsRefusedAndNothingIsWritten(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	before := p.read("project.pmo")
	input := "add design First --id first\n" + strings.Repeat("# filler\n", 64*mib/9+1)
	wantTooLarge(t, p.pmoIn(input, "batch"), "64 MiB")
	jsonl := `{"cmd":"add","args":["design","First","--id","first"]}` + "\n" + strings.Repeat("\n", 64*mib)
	wantTooLarge(t, p.pmoIn(jsonl, "batch", "--jsonl"), "64 MiB")
	if p.read("project.pmo") != before {
		t.Error("the store changed after a refused batch")
	}
}

func TestAnAttachmentOverItsLimitIsRefused(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "design", "Rule", "--id", "rule")
	p.sparse("movie.mov", 64*mib+1)
	wantTooLarge(t, p.pmo("attach", "rule", "movie.mov"), "64 MiB")
	p.sparse("fits.png", 64*mib)
	p.pmoOK("attach", "rule", "fits.png")
}

// The store file, and the files that the merge drivers of git are handed, are read within the limit of a store file: a
// file over it is refused with exit 2 and the code usage, and nothing is written.
func TestTheStoreFileAndTheMergeDriversAreBoundedToo(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "feature", "Keep")
	p.write("ok.txt", "x\n")
	ok := filepath.Join(p.dir, "ok.txt")
	big := p.sparse("big.txt", 256*mib+1)
	for _, args := range [][]string{
		{"merge-file", ok, ok, big},
		{"merge-file", big, ok, ok},
		{"merge-doc", ok, big, ok, "DOC.md"},
		{"merge-attrs", ok, ok, big},
	} {
		wantTooLarge(t, p.pmo(args...), "256 MiB")
	}
	r := p.pmo("--json", "merge-file", ok, ok, big)
	if !strings.Contains(r.err, `"code":"usage"`) || !strings.Contains(r.err, `"exit":2`) {
		t.Errorf("--json: %+v", r)
	}

	// the store itself, in a project of its own so that no other test reads it
	q := newProject(t)
	if err := os.Truncate(filepath.Join(q.dir, "project.pmo"), 256*mib+1); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"list"}, {"summary"}, {"add", "feature", "X"}, {"check"}, {"render"}, {"text"}} {
		wantTooLarge(t, q.pmo(args...), "256 MiB")
	}
}
