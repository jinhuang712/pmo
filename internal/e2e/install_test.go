package e2e

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// A second build on another day or as another user must preserve the
// manifest. Check the metadata responsible for the original mismatch.
func TestReleaseArchiveHeaders(t *testing.T) {
	t.Parallel()
	root, releases := builtRelease(t)
	for _, platform := range []string{"darwin_amd64", "darwin_arm64", "linux_amd64", "linux_arm64"} {
		t.Run(platform, func(t *testing.T) {
			archive := filepath.Join(releases, releaseVersion, "pmo_"+platform+".tar.gz")
			file, err := os.Open(filepath.Clean(archive))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = file.Close() }()
			z, err := gzip.NewReader(file)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = z.Close() }()
			if z.Name != "" || !z.ModTime.IsZero() {
				t.Fatal("gzip header depends on the build")
			}
			checkArchiveMembers(t, tar.NewReader(z), root)
		})
	}
}

func checkArchiveMembers(t *testing.T, archive *tar.Reader, root string) {
	t.Helper()
	for _, name := range []string{"pmo", "LICENSE", "LICENSE-klauspost-compress"} {
		h, err := archive.Next()
		if err != nil {
			t.Fatal(err)
		}
		want := int64(0o644)
		if name == "pmo" {
			want = 0o755
		}
		if h.Name != name || h.Typeflag != tar.TypeReg || h.Mode != want || h.Size <= 0 || h.Uid != 0 || h.Gid != 0 || h.Uname != "" || h.Gname != "" || !h.ModTime.Equal(time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)) {
			t.Fatalf("unexpected member: %+v", h)
		}
		if name == "LICENSE" {
			licence, err := io.ReadAll(archive)
			p := project{t: t, dir: root}
			if err != nil || string(licence) != p.read("LICENSE") {
				t.Fatal("incorrect licence")
			}
		}
	}
	if _, err := archive.Next(); err != io.EOF {
		t.Fatalf("expected end of archive, got %v", err)
	}
}

// releaseVersion is the version that the test release is built as.
const releaseVersion = "9.8.7"

var (
	releaseCacheOnce sync.Once
	releaseCacheRoot string
	releaseCacheErr  error
)

// cachedRelease builds the archives of a release once per test process so tests do not repeat 4 cross-builds.
func cachedRelease() (root, dist string, err error) {
	releaseCacheOnce.Do(func() {
		releaseCacheRoot, releaseCacheErr = moduleRoot()
		if releaseCacheErr != nil {
			return
		}
		dir, err := os.MkdirTemp("", "pmo-e2e-release-")
		if err != nil {
			releaseCacheErr = err
			return
		}
		releaseCacheDir = dir
		distDir := filepath.Join(dir, releaseVersion)
		env := append(os.Environ(), "PMO_DIST="+distDir)
		if r := runEnv(releaseCacheRoot, env, filepath.Join(releaseCacheRoot, "scripts", "build-release.sh"), releaseVersion); r.code != 0 {
			releaseCacheErr = os.ErrInvalid
			panic("build-release.sh: " + r.out + r.err)
		}
	})
	if releaseCacheErr != nil {
		return "", "", releaseCacheErr
	}
	return releaseCacheRoot, filepath.Join(releaseCacheDir, releaseVersion), nil
}

// builtRelease copies the cached release archives into a per-test directory so destructive checksum tests stay isolated.
func builtRelease(t *testing.T) (root, releases string) {
	t.Helper()
	extended(t, "cross-build and install the release archives")
	skipIfPacked(t, "release archive install does not depend on packed store")
	root, srcDist, err := cachedRelease()
	if err != nil {
		t.Fatal(err)
	}
	releases = t.TempDir()
	dstDist := filepath.Join(releases, releaseVersion)
	if err := os.MkdirAll(dstDist, 0o750); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(srcDist)
	if err != nil {
		t.Fatal(err)
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		if err := copyFile(filepath.Join(srcDist, ent.Name()), filepath.Join(dstDist, ent.Name())); err != nil {
			t.Fatal(err)
		}
	}
	return root, releases
}

func copyFile(src, dst string) error {
	in, err := os.Open(filepath.Clean(src))
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(filepath.Clean(dst))
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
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
