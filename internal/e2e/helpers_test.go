// Package e2e runs the real pmo binary against real git repositories.
package e2e

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	// The tests run the built program, which go cannot see. Importing its code makes a change to it run them again.
	_ "github.com/jinhuang712/pmo/internal/cli"
	"github.com/jinhuang712/pmo/internal/store"
)

var (
	pmoBin          string
	releaseCacheDir string
)

func TestMain(m *testing.M) {
	os.Exit(buildAndRun(m))
}

func buildAndRun(m *testing.M) int {
	defer endBrowsers()
	defer func() {
		if blankDir != "" {
			_ = os.RemoveAll(blankDir)
		}
	}()
	defer func() {
		if releaseCacheDir != "" {
			_ = os.RemoveAll(releaseCacheDir)
		}
	}()
	if bin := strings.TrimSpace(os.Getenv("PMO_TEST_BIN")); bin != "" {
		abs, err := filepath.Abs(filepath.Clean(bin))
		if err != nil {
			panic(err)
		}
		abs = filepath.Clean(abs)
		info, err := os.Stat(abs) // #nosec G703 -- PMO_TEST_BIN explicitly selects the prebuilt binary under test
		if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
			panic("PMO_TEST_BIN must point to an executable binary: " + bin)
		}
		pmoBin = abs
		return m.Run()
	}
	dir, err := os.MkdirTemp("", "pmo-e2e-")
	if err != nil {
		panic(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	root, err := moduleRoot()
	if err != nil {
		panic(err)
	}
	pmoBin = filepath.Join(dir, "pmo")
	// The program is built without -race even when the tests run with it. pmo starts no goroutine, so -race has
	// nothing to find in it, and a clash of two pmo processes on one store lies outside what -race sees. A program
	// built with -race starts so slowly that the suite ran past ten minutes in CI.
	build := exec.CommandContext(context.Background(), "go", "build", "-o", pmoBin, "./cmd/pmo")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		panic("go build failed: " + err.Error() + "\n" + string(out))
	}
	return m.Run()
}

func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", os.ErrNotExist
		}
		dir = up
	}
}

// result is what one run of a program gave.
type result struct {
	out, err string
	code     int
}

// run starts a program in dir with the given stdin and waits for it.
func run(dir, stdin, name string, args ...string) result {
	cmd := start(dir, stdin, name, args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	return result{out: out.String(), err: errb.String(), code: exitCode(err)}
}

func start(dir, stdin, name string, args ...string) *exec.Cmd {
	return startEnv(dir, stdin, nil, name, args...)
}

// runEnv is run with more environment variables.
func runEnv(dir string, env []string, name string, args ...string) result {
	cmd := startEnv(dir, "", env, name, args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	return result{out: out.String(), err: errb.String(), code: exitCode(err)}
}

func startEnv(dir, stdin string, env []string, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(context.Background(), name, args...)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), env...), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	return cmd
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		return ee.ExitCode()
	}
	return -1
}

// project is a temp directory with a real git repository and one pmo store.
type project struct {
	t   *testing.T
	dir string
}

// packedRun says that this run of the suite packs every store right after it is made, so that every test of the
// commands runs on the packed form too. PMO_E2E_PACKED=1 asks for it.
func packedRun() bool { return os.Getenv("PMO_E2E_PACKED") == "1" }

func newProject(t *testing.T) *project {
	t.Helper()
	p := &project{t: t, dir: t.TempDir()}
	if err := os.CopyFS(p.dir, os.DirFS(blankProject(t))); err != nil {
		t.Fatal(err)
	}
	return p
}

var (
	blankOnce sync.Once
	blankDir  string
	blankErr  string
)

// blankProject is a folder made once for the run as newProject would make it: a git repository with a store that
// pmo init made, packed in the run on packed stores. Each newProject copies it, since the twenty git processes of
// an init cost more than the rest of most tests. The tests of init itself make their own.
func blankProject(t *testing.T) string {
	t.Helper()
	blankOnce.Do(func() {
		dir, err := os.MkdirTemp("", "pmo-e2e-blank-")
		if err != nil {
			blankErr = err.Error()
			return
		}
		blankDir = dir
		steps := [][]string{{"git", "init", "-q"}, {pmoBin, "init"}}
		if packedRun() {
			steps = append(steps, []string{pmoBin, "upgrade"})
		}
		for _, s := range steps {
			if r := run(dir, "", s[0], s[1:]...); r.code != 0 {
				blankErr = fmt.Sprintf("%v: exit %d\n%s%s", s, r.code, r.out, r.err)
				return
			}
		}
	})
	if blankErr != "" {
		t.Fatal("the blank project: " + blankErr)
	}
	return blankDir
}

// storeAttr is the line of .gitattributes for the store, in the form that this run gives it.
func storeAttr() string {
	if packedRun() {
		return "*.pmo binary merge=pmo diff=pmo\n"
	}
	return "*.pmo merge=pmo\n"
}

// initAttrs is the default .gitattributes lines written by pmo init for the store and .gitattributes itself.
func initAttrs() string { return storeAttr() + ".gitattributes merge=pmo-attrs\n" }

// textOnly skips a test in the run on packed stores, for a test about the text form itself. The reason says why.
func (p *project) textOnly(reason string) {
	p.t.Helper()
	if packedRun() {
		p.t.Skip("text form only: " + reason)
	}
}

// skipIfPacked skips a test under PMO_E2E_PACKED=1 when the packed store form makes no difference or is already
// tested directly in normal runs.
func skipIfPacked(t *testing.T, reason string) {
	t.Helper()
	if packedRun() {
		t.Skip("skipped under PMO_E2E_PACKED=1: " + reason)
	}
}

func (p *project) pmo(args ...string) result { return run(p.dir, "", pmoBin, args...) }

func (p *project) pmoIn(stdin string, args ...string) result {
	return run(p.dir, stdin, pmoBin, args...)
}

// pmoOK runs pmo and fails the test unless it exits 0. It returns stdout.
func (p *project) pmoOK(args ...string) string {
	p.t.Helper()
	r := p.pmo(args...)
	if r.code != 0 {
		p.t.Fatalf("pmo %v: exit %d\nstdout: %s\nstderr: %s", args, r.code, r.out, r.err)
	}
	return r.out
}

// add makes an item and returns its ID.
func (p *project) add(args ...string) string {
	p.t.Helper()
	out := p.pmoOK(append([]string{"add"}, args...)...)
	f := strings.Fields(out)
	if len(f) < 3 {
		p.t.Fatalf("add printed %q", out)
	}
	return f[0]
}

func (p *project) git(args ...string) string {
	p.t.Helper()
	r := run(p.dir, "", "git", args...)
	if r.code != 0 {
		p.t.Fatalf("git %v: exit %d\n%s%s", args, r.code, r.out, r.err)
	}
	return r.out
}

func (p *project) read(name string) string {
	p.t.Helper()
	b, err := os.ReadFile(filepath.Clean(filepath.Join(p.dir, name)))
	if err != nil {
		p.t.Fatal(err)
	}
	return string(b)
}

// storeText is the text form of the store, in whatever form the file has, as pmo text prints it.
func (p *project) storeText() string {
	p.t.Helper()
	return p.pmoOK("text")
}

// putStore writes a text as the store, as a person who edits the file by hand. In the run on packed stores the text
// is packed first, as a merge or another pmo could leave it.
func (p *project) putStore(text string) {
	p.t.Helper()
	if !packedRun() {
		p.write(store.FileName, text)
		return
	}
	m, err := store.Parse([]byte(text))
	if err != nil {
		p.t.Fatal(err)
	}
	m.Pack()
	data, err := m.File()
	if err != nil {
		p.t.Fatal(err)
	}
	p.write(store.FileName, string(data))
}

func (p *project) write(name, text string) {
	p.t.Helper()
	if err := os.WriteFile(filepath.Join(p.dir, name), []byte(text), 0o600); err != nil {
		p.t.Fatal(err)
	}
}

// cmdRun is a pmo process that has been started and not yet waited for.
type cmdRun struct {
	cmd      *exec.Cmd
	out, err bytes.Buffer
}

func startPmo(dir string, args ...string) *cmdRun {
	c := &cmdRun{cmd: start(dir, "", pmoBin, args...)}
	c.cmd.Stdout, c.cmd.Stderr = &c.out, &c.err
	if err := c.cmd.Start(); err != nil {
		panic(err)
	}
	return c
}

func (c *cmdRun) wait() result {
	err := c.cmd.Wait()
	return result{out: c.out.String(), err: c.err.String(), code: exitCode(err)}
}

// pmoInOK runs pmo with stdin and fails the test unless it exits 0.
func (p *project) pmoInOK(stdin string, args ...string) {
	p.t.Helper()
	r := p.pmoIn(stdin, args...)
	if r.code != 0 {
		p.t.Fatalf("pmo %v: exit %d\nstdout: %s\nstderr: %s", args, r.code, r.out, r.err)
	}
}

// noHints is what a command says on stderr besides its hints, which nothing turns off: what a test of another
// line of stderr compares.
func noHints(stderr string) string {
	var kept []string
	for line := range strings.SplitAfterSeq(stderr, "\n") {
		if !strings.HasPrefix(line, "pmo: hint: ") {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "")
}
