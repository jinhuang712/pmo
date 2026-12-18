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

func fifoBatch(t *testing.T, p *project, input string, flags ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := start(p.dir, input, pmoBin, append([]string{"batch"}, flags...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stop := context.AfterFunc(ctx, func() { _ = cmd.Process.Kill() })
	defer stop()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("batch %v: %v (%v)\nstdout: %s\nstderr: %s", flags, err, ctx.Err(), &stdout, &stderr)
	}
	return result{out: stdout.String(), err: stderr.String()}
}
