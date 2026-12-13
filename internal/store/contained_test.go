package store_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

func TestReservedNamesTheFilesPmoNeverWritesAt(t *testing.T) {
	for _, rel := range []string{".git/hooks/post-commit", "docs/.git/config", ".GIT/x", "project.pmo", "sub/project.pmo.lock", "Project.PMO"} {
		if store.Reserved(rel) == "" {
			t.Errorf("%s is not reserved", rel)
		}
	}
	for _, rel := range []string{"README.md", "docs/.github/x.md", "gitignore", "project.pmo.md", "a/b/c.png", ".gitattributes"} {
		if why := store.Reserved(rel); why != "" {
			t.Errorf("%s is reserved: %s", rel, why)
		}
	}
}

// outside makes a folder next to the repository, which no path of the store may reach.
func outside(t *testing.T) (repo, out string) {
	t.Helper()
	base := t.TempDir()
	repo, out = filepath.Join(base, "repo"), filepath.Join(base, "out")
	for _, d := range []string{repo, filepath.Join(repo, "inner"), out} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	return repo, out
}

func link(t *testing.T, target, name string) {
	t.Helper()
	if err := os.Symlink(target, name); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
}

func TestContainedRefusesAPathThatLeavesTheFolderThroughALink(t *testing.T) {
	repo, out := outside(t)
	if err := os.WriteFile(filepath.Join(out, "x.md"), []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	link(t, out, filepath.Join(repo, "docs"))                                     // a folder that leads out
	link(t, filepath.Join(out, "gone"), filepath.Join(repo, "dangling"))          // a link that leads nowhere
	link(t, filepath.Join(out, "x.md"), filepath.Join(repo, "x.md"))              // a file that leads out
	link(t, "inner", filepath.Join(repo, "alias"))                                // a link that stays inside
	link(t, filepath.Join(repo, "alias"), filepath.Join(repo, "twice"))           // a link to a link inside
	link(t, filepath.Join("..", "..", "out"), filepath.Join(repo, "inner", "up")) // a relative link that climbs out
	for rel, want := range map[string]string{
		"docs/NOTES.md":         "leaves the repository through the link docs",
		"docs/a/b/c.md":         "leaves the repository through the link docs",
		"x.md":                  "leaves the repository through the link x.md",
		"dangling":              "leads nowhere",
		"inner/up/deep.md":      "leaves the repository through the link inner/up",
		"../out/x.md":           store.PathRules,
		"/tmp/x.md":             store.PathRules,
		".git/hooks/pre-commit": "is inside .git",
		"project.pmo":           "is the store or its lock",
	} {
		err := store.Contained(repo, rel)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want a message with %q", rel, err, want)
		}
	}
	for _, rel := range []string{"README.md", "new/dir/doc.md", "inner/a.md", "alias/a.md", "twice/a.md", "inner"} {
		if err := store.Contained(repo, rel); err != nil {
			t.Errorf("%s: %v", rel, err)
		}
	}
}

func TestContainedTakesAFolderThatIsItselfBehindALink(t *testing.T) {
	repo, _ := outside(t)
	base := filepath.Dir(repo)
	alias := filepath.Join(base, "alias")
	link(t, repo, alias)
	if err := store.Contained(alias, "inner/a.md"); err != nil {
		t.Errorf("a store reached through a link: %v", err)
	}
}

func TestContainedSaysWhichPartMustBeAFolder(t *testing.T) {
	repo, _ := outside(t)
	if err := os.WriteFile(filepath.Join(repo, "Guides.md"), []byte("# mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := store.Contained(repo, "Guides.md/index.md")
	if err == nil || err.Error() != "path Guides.md/index.md needs Guides.md to be a folder, and it is a file" {
		t.Fatalf("got %v", err)
	}
	if err := store.Contained(repo, "Guides.md"); err != nil {
		t.Fatalf("the file itself: %v", err)
	}
	if err := store.Contained(repo, "inner/new/x.md"); err != nil {
		t.Fatalf("a folder: %v", err)
	}
}
