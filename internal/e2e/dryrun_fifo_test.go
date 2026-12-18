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

func TestMarkdownAnchorNamedPipeDoesNotBlockCommands(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	if err := os.Mkdir(filepath.Join(p.dir, "notes"), 0o750); err != nil {
		t.Fatal(err)
	}
	const guide = "notes/guide.md"
	p.write(guide, "## Setup\n")
	p.pmoInOK("Read the [setup guide](notes/guide.md#setup).\n",
		"add", "feature", "Guide", "--id", "guide", "--body", "-")
	p.pmoOK("check")
	putFIFO(t, p, guide)
	stored := p.storeText()

	t.Run("JSONL dry run", func(t *testing.T) {
		const input = `{"cmd":"add","args":["feature","Preview","--id","preview"]}` + "\n"
		r := fifoBatch(t, p, input, "--jsonl", "--dry-run")
		if files := dryLine(t, r); !slices.Equal(files, []string{"project.pmo"}) {
			t.Errorf("would write %v, want project.pmo alone", files)
		}
	})
	t.Run("empty dry run", func(t *testing.T) {
		if files := dryLine(t, fifoBatch(t, p, "", "--dry-run")); len(files) != 0 {
			t.Errorf("empty batch would write %v", files)
		}
	})
	if got := p.storeText(); got != stored {
		t.Error("a preview changed the store")
	}
	t.Run("add", func(t *testing.T) {
		fifoOK(t, p, "add", "feature", "Actual", "--id", "actual")
	})
	t.Run("check", func(t *testing.T) {
		fifoOK(t, p, "check")
	})
}

func TestDashboardTranslationNamedPipeIsRefusedWithoutBlockingOtherCommands(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("upgrade")
	const labels = "labels.json"
	p.write(labels, `{"lang":"zh-CN","strings":{"panel.roadmap":"路线图"}}`)
	p.pmoOK("dashboard", "--i18n", labels)
	page := p.read("pmo.html")
	p.add("feature", "Newer than the page", "--id", "newer")
	if got := p.read("pmo.html"); got == page {
		t.Fatal("fixture did not refresh the dashboard")
	}
	p.write("pmo.html", page)
	putFIFO(t, p, labels)

	t.Run("dashboard", func(t *testing.T) {
		fifoRefusal(t, p, labels, "dashboard")
	})
	t.Run("list", func(t *testing.T) {
		fifoOK(t, p, "list")
	})
	t.Run("add", func(t *testing.T) {
		fifoOK(t, p, "add", "feature", "Actual", "--id", "actual")
	})
	if got := p.read("pmo.html"); got != page {
		t.Error("the stale dashboard was replaced")
	}
}

func TestDashboardOutputNamedPipeDoesNotBlockOtherCommands(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("dashboard")
	putFIFO(t, p, "pmo.html")
	t.Run("list", func(t *testing.T) {
		fifoOK(t, p, "list")
	})
	t.Run("add", func(t *testing.T) {
		fifoOK(t, p, "add", "feature", "Actual", "--id", "actual")
	})
}

func TestCheckSkipsATestSourceNamedPipe(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.write("real_test.go", "package example\n\nimport \"testing\"\n\nfunc TestReal(t *testing.T) {}\n")
	p.pmoOK("add", "feature", "Tested", "--id", "tested", "--status", "verified", "--proof", "TestReal")
	putFIFO(t, p, "pipe_test.go")

	t.Run("check", func(t *testing.T) {
		r := fifoOK(t, p, "check")
		if strings.Contains(r.err, "proof names a test or file") {
			t.Errorf("the real test was missed:\n%s", r.err)
		}
	})
	t.Run("evidence", func(t *testing.T) {
		r := fifoOK(t, p, "list", "feature", "--evidence", ":any", "--titles")
		if !strings.Contains(r.out, "tested") {
			t.Errorf("the test proof was missed:\n%s", r.out)
		}
	})
}

func TestGitSetupRefusesNamedPipes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, file, command string
	}{
		{"init ignore", ".gitignore", "init"},
		{"init attributes", ".gitattributes", "init"},
		{"init hook", filepath.Join(".git", "hooks", "post-merge"), "init"},
		{"init store", "project.pmo", "init"},
		{"dashboard ignore", ".gitignore", "dashboard"},
		{"dashboard store", "project.pmo", "dashboard"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := newProject(t)
			putFIFO(t, p, tc.file)
			fifoRefusal(t, p, filepath.Base(tc.file), tc.command)
		})
	}
}

func putFIFO(t *testing.T, p *project, name string) {
	t.Helper()
	path := filepath.Join(p.dir, name)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if after, err := os.Lstat(path); err != nil || !os.SameFile(before, after) || after.Mode()&os.ModeNamedPipe == 0 {
			t.Errorf("%s: the named pipe changed: %v, %v", name, after, err)
		}
	})
}

func fifoOK(t *testing.T, p *project, args ...string) result {
	t.Helper()
	r := fifoCommand(t, p, "", args...)
	if r.code != 0 {
		t.Fatalf("%v: exit %d\nstdout: %s\nstderr: %s", args, r.code, r.out, r.err)
	}
	return r
}

func fifoRefusal(t *testing.T, p *project, file string, args ...string) {
	t.Helper()
	r := fifoCommand(t, p, "", args...)
	if r.code != 1 || (!strings.Contains(r.err, "named pipe") && !strings.Contains(r.out, "named pipe")) ||
		(!strings.Contains(r.err, file) && !strings.Contains(r.out, file)) {
		t.Errorf("%v: exit %d, want 1 and a named pipe refusal for %s\nstdout: %s\nstderr: %s",
			args, r.code, file, r.out, r.err)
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
