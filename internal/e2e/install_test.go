package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// releaseVersion is the version that the test release is built as.
const releaseVersion = "9.8.7"

// builtRelease builds the archives of a release as the release workflow does, and lays them out as install.sh
// finds them: <folder>/<version>/<file>. It gives the address of the folder.
func builtRelease(t *testing.T) (root, releases string) {
	t.Helper()
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	releases = t.TempDir()
	env := append(os.Environ(), "PMO_DIST="+filepath.Join(releases, releaseVersion))
	if r := runEnv(root, env, filepath.Join(root, "scripts", "build-release.sh"), releaseVersion); r.code != 0 {
		t.Fatalf("build-release.sh: %s%s", r.out, r.err)
	}
	return root, releases
}

// install runs install.sh against a folder of releases, and gives what it said and the folder it installed in.
func install(t *testing.T, root, releases string) (result, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "bin")
	env := append(os.Environ(), "PMO_RELEASES=file://"+releases, "PMO_VERSION=v"+releaseVersion, "PMO_INSTALL_DIR="+dir)
	return runEnv(root, env, "sh", filepath.Join(root, "install.sh")), dir
}

// A person with no Go installs pmo with install.sh: it takes the archive of a release for this system, checks it
// and puts the program in a folder, and the program says the version of the release.
func TestInstallPutsThePmoOfAReleaseInAFolder(t *testing.T) {
	t.Parallel()
	root, releases := builtRelease(t)
	r, dir := install(t, root, releases)
	want := "installed pmo " + releaseVersion + "  formats 1 2  packed 1 in " + dir + "\n"
	if r.code != 0 || !strings.HasPrefix(r.out, want) {
		t.Fatalf("install.sh: exit %d\n%s%s\nwant it to start with %q", r.code, r.out, r.err, want)
	}
	if !strings.Contains(r.out, dir+" is not on your PATH") {
		t.Errorf("install.sh did not say that the folder is not on the PATH:\n%s", r.out)
	}
	if got := run(t.TempDir(), "", filepath.Join(dir, "pmo"), "version"); got.code != 0 || !strings.HasPrefix(got.out, "pmo "+releaseVersion+" ") {
		t.Errorf("the installed pmo: %+v", got)
	}
	if again, _ := install(t, root, releases); again.code != 0 {
		t.Errorf("a second install over the first: %+v", again)
	}
	archive := filepath.Join(releases, releaseVersion, "pmo_linux_amd64.tar.gz")
	if list := run(root, "", "tar", "-tzf", archive); list.code != 0 || list.out != "pmo\nLICENSE\nLICENSE-klauspost-compress\n" {
		t.Errorf("an archive holds the program, its licence and the licence of its library: %+v", list)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Errorf("the folder holds %d files, want pmo alone: %v", len(entries), err)
	}
}

// An archive that does not match the checksums of its release is not installed.
func TestInstallRefusesAnArchiveThatDoesNotMatchItsChecksum(t *testing.T) {
	t.Parallel()
	root, releases := builtRelease(t)
	archives, err := filepath.Glob(filepath.Join(releases, releaseVersion, "pmo_*.tar.gz"))
	if err != nil || len(archives) != 4 {
		t.Fatalf("a release has an archive for each of the four systems, and this one has %d: %v", len(archives), err)
	}
	for _, a := range archives {
		if err := os.WriteFile(a, []byte("not what was released"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r, dir := install(t, root, releases)
	if r.code != 1 || !strings.Contains(r.err, "does not match its checksum, so nothing was installed") {
		t.Errorf("install.sh: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(dir, "pmo")); !os.IsNotExist(err) {
		t.Errorf("a pmo was installed all the same: %v", err)
	}
}
