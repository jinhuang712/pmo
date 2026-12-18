//go:build darwin || linux

package e2e

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestDryBatchDoesNotReadAFIFOAtAGeneratedDocPath(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("design", "Original", "--id", "sample")
	doc := filepath.Join(p.dir, "DESIGNS.md")
	p.remove("DESIGNS.md")
	if err := syscall.Mkfifo(doc, 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Lstat(doc)
	if err != nil {
		t.Fatal(err)
	}

	r := fifoBatch(t, p, "set sample title=Changed\n", "--dry-run")
	if files := dryLine(t, r); !slices.Equal(files, []string{"project.pmo"}) {
		t.Errorf("would write %v, want project.pmo alone", files)
	}
	if !strings.Contains(r.err, "pmo: kept DESIGNS.md:") {
		t.Errorf("the named pipe was not reported as kept:\n%s", r.err)
	}
	if after, err := os.Lstat(doc); err != nil || after.Mode()&os.ModeNamedPipe == 0 || !os.SameFile(before, after) {
		t.Errorf("the named pipe changed: %v, %v", after, err)
	}
	wantLines(t, p.pmoOK("show", "sample"), "title:    Original")
}

func TestBatchDoesNotReadAFIFOAtTheAttributesPath(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	attrs := filepath.Join(p.dir, ".gitattributes")
	p.remove(".gitattributes")
	if err := syscall.Mkfifo(attrs, 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Lstat(attrs)
	if err != nil {
		t.Fatal(err)
	}

	const batch = "add doc Manual --id manual --path MANUAL.md\n"
	r := fifoBatch(t, p, batch, "--dry-run")
	if files := dryLine(t, r); !slices.Equal(files, []string{"MANUAL.md", "project.pmo"}) {
		t.Errorf("would write %v, want MANUAL.md and project.pmo", files)
	}
	if _, err := os.Lstat(filepath.Join(p.dir, "MANUAL.md")); !os.IsNotExist(err) {
		t.Fatalf("preview changed the document path: %v", err)
	}
	fifoBatch(t, p, batch)
	if after, err := os.Lstat(attrs); err != nil || after.Mode()&os.ModeNamedPipe == 0 || !os.SameFile(before, after) {
		t.Errorf("the named pipe changed: %v, %v", after, err)
	}
	wantLines(t, p.pmoOK("show", "manual"), "title:    Manual")
}

func TestAStoreNamedPipeIsRefusedWithoutAWriter(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	path := filepath.Join(p.dir, "project.pmo")
	p.remove("project.pmo")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		args  []string
		input string
		code  int
	}{
		{args: []string{"list"}, code: 1},
		{args: []string{"batch", "--dry-run"}, input: "add feature 'Complete input'\n", code: 1},
		{args: []string{"text"}, code: 1},
		{args: []string{"version", "--json"}, code: 0},
	} {
		r := fifoCommand(t, p, test.input, test.args...)
		if r.code != test.code || !strings.Contains(r.out, "named pipe") {
			t.Errorf("%v: exit %d, want %d with refusal\nstdout: %s\nstderr: %s", test.args, r.code, test.code, r.out, r.err)
		}
	}
	if after, err := os.Lstat(path); err != nil || !os.SameFile(before, after) {
		t.Errorf("the named pipe changed: %v, %v", after, err)
	}
}

func fifoBatch(t *testing.T, p *project, input string, flags ...string) result {
	t.Helper()
	r := fifoCommand(t, p, input, append([]string{"batch"}, flags...)...)
	if r.code != 0 {
		t.Fatalf("batch %v: exit %d\nstdout: %s\nstderr: %s", flags, r.code, r.out, r.err)
	}
	return r
}

func fifoCommand(t *testing.T, p *project, input string, args ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := start(p.dir, input, pmoBin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stop := context.AfterFunc(ctx, func() { _ = cmd.Process.Kill() })
	defer stop()
	err := cmd.Wait()
	code := exitCode(err)
	if ctx.Err() != nil || code < 0 {
		t.Fatalf("%v: %v (%v)\nstdout: %s\nstderr: %s", args, err, ctx.Err(), &stdout, &stderr)
	}
	return result{out: stdout.String(), err: stderr.String(), code: code}
}
