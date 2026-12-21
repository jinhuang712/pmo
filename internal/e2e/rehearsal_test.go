package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Exercise the actual helper, git and pmo in a small disconnected repository.
// Substitute the already built binary and a controllable check instead of
// calling the release suite recursively from inside that same suite.
func TestRehearsalKeepsAcceptanceOpen(t *testing.T) {
	extended(t, "rehearse the tag in a disposable clone")
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add release v9.8.7 --id v9-8-7
add checkpoint Adoption --id adopt --status agreed
add taskset Documentation --id stage-readme-doc-alignment --on release
add taskset Checks --id repo-seven-checks --on release
link v9-8-7 ships adopt
`, "batch")
	tools := prepareRehearsal(t, p)
	guard := buildReleaseGuard(t)
	before := p.git("show-ref")
	for _, code := range []string{"0", "1"} {
		tmp := t.TempDir()
		env := []string{
			"TMPDIR=" + tmp, "PATH=" + tools + string(os.PathListSeparator) + os.Getenv("PATH"),
			"TEST_PMO=" + pmoBin, "TEST_GUARD=" + guard, "TEST_CHECK_EXIT=" + code,
		}
		r := runEnv(p.dir, env, "bash", "scripts/release.sh", "--dry-run", releaseVersion)
		if p.git("show-ref") != before || p.git("status", "--porcelain") != "" {
			t.Fatal("rehearsal changed the source checkout")
		}
		dirs, err := filepath.Glob(filepath.Join(tmp, "pmo-release.*", "repo"))
		if err != nil || len(dirs) != 1 {
			t.Fatalf("scratch checkout: %v %v, %+v", dirs, err, r)
		}
		repo := &project{t: t, dir: dirs[0]}
		if code == "1" {
			if r.code == 0 || repo.git("tag", "--list") != "" || repo.git("rev-parse", "HEAD") != p.git("rev-parse", "HEAD") {
				t.Fatalf("failed rehearsal did not roll back: %+v", r)
			}
			wantAll(t, r.err, "a check failed")
			continue
		}
		if r.code != 0 || strings.TrimSpace(repo.git("tag", "--list")) != "v"+releaseVersion {
			t.Fatalf("rehearsal: %+v", r)
		}
		wantAll(t, r.out, "rehearsal checks passed", "delivery conditions remain open", "ships adopt", "stage-readme-doc-alignment", "repo-seven-checks")
		checkRehearsalReport(t, repo, tmp)
		if got := repo.pmoOK("diff", "HEAD~1", "HEAD"); got != "" {
			t.Fatalf("rehearsal recorded changes to the plan: %s", got)
		}
	}
}

func checkRehearsalReport(t *testing.T, repo *project, tmp string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(tmp, "pmo-review.*", "delivery.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("missing delivery report: %v %v", files, err)
	}
	data, err := os.ReadFile(filepath.Clean(files[0]))
	if err != nil || string(data) != repo.pmo("check", "v9-8-7", "--delivery", "--json").out {
		t.Fatal("saved report differs from the candidate assessment")
	}
}

type guardCache struct {
	once sync.Once
	dir  string
	bin  string
	err  error
}

var releaseGuardCache guardCache

func (c *guardCache) get() (string, error) {
	c.once.Do(func() {
		root, err := moduleRoot()
		if err != nil {
			c.err = err
			return
		}
		dir, err := os.MkdirTemp("", "pmo-e2e-guard-")
		if err != nil {
			c.err = err
			return
		}
		c.dir = dir
		bin := filepath.Join(dir, "releaseguard")
		flags := "-X github.com/jinhuang712/pmo/internal/cli.Version=" + releaseVersion
		if r := run(root, "", "go", "build", "-ldflags", flags, "-o", bin, "./scripts/releaseguard"); r.code != 0 {
			c.err = os.ErrInvalid
			panic("build releaseguard: " + r.out + r.err)
		}
		c.bin = bin
	})
	return c.bin, c.err
}

func buildReleaseGuard(t *testing.T) string {
	t.Helper()
	bin, err := releaseGuardCache.get()
	if err != nil {
		t.Fatal(err)
	}
	return bin
}

func prepareRehearsal(t *testing.T, p *project) string {
	t.Helper()
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"scripts", "internal/cli", ".claude-plugin", ".antigravity-plugin", "tools", "service"} {
		if err := os.MkdirAll(filepath.Join(p.dir, name), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"scripts/release.sh", "scripts/release-preflight.sh", "scripts/release-receipt.sh", "install.sh"} {
		helper, err := os.ReadFile(filepath.Clean(filepath.Join(root, name)))
		if err != nil {
			t.Fatal(err)
		}
		p.write(name, string(helper))
	}
	p.write(".gitignore", "/bin/\n/dist/\n")
	p.write("service/gh", fakeReleaseService)
	p.write("service/sleep", fakeReleaseDelay)
	p.write("README.md", "# Rehearsal\n")
	p.write("internal/cli/cli.go", "var Version = \"0.0.1\"\n")
	for _, name := range []string{".claude-plugin", ".antigravity-plugin"} {
		p.write(name+"/plugin.json", `{"version": "0.0.1"}`)
	}
	p.write("tools/go", `#!/bin/sh
set -eu
mkdir -p bin
case "$3" in
	bin/pmo) ln -sf "$TEST_PMO" "$3" ;;
	bin/releaseguard) ln -sf "$TEST_GUARD" "$3" ;;
	*) exit 1 ;;
esac
`)
	p.write("scripts/release-checks.sh", "#!/bin/sh\n"+`go build -o bin/pmo ./cmd/pmo || exit 1
if [ "$TEST_CHECK_EXIT" != 0 ]; then echo "test check failure" >&2; fi
exit "$TEST_CHECK_EXIT"
`)
	// Both the source and its clones must see the executable bits from git.
	p.git("add", "-A")
	executable := []string{"tools/go", "service/gh", "service/sleep", "scripts/release-checks.sh", "scripts/release-preflight.sh", "scripts/release-receipt.sh"}
	p.git(append([]string{"update-index", "--chmod=+x"}, executable...)...)
	p.git("commit", "-qm", "Rehearsal fixture")
	p.git(append([]string{"checkout-index", "--force", "--"}, executable...)...)
	return filepath.Join(p.dir, "tools")
}
