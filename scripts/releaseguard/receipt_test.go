package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLookupNeedsDefiniteAbsence(t *testing.T) {
	const tag = "v1.2.3"
	const entry = `{"id":1,"tag_name":"v1.2.3"}`
	for _, body := range []string{"", "null", "[]", "[null]", "[[{}]]", "[[]]{}", "[[" + entry + "],[" + entry + "]]"} {
		if _, err := lookup(strings.NewReader(body), tag); err == nil {
			t.Errorf("accepted %q", body)
		}
	}
	if r, err := lookup(strings.NewReader("[[]]"), tag); err != nil || r != nil {
		t.Fatalf("empty listing: %+v %v", r, err)
	}
	if r, err := lookup(strings.NewReader("[["+entry+"]]"), "v1.2"); err != nil || r != nil {
		t.Fatal("tag prefix matched")
	}
}

func TestReceiptRequiresExactAssets(t *testing.T) {
	sizes := map[string]int64{"a": 1, "b": 2}
	regular, pre := false, true
	r := publication{Draft: &regular, Prerelease: &regular, Published: time.Unix(1, 0), Assets: []asset{{1, "a", "uploaded", 1}, {2, "b", "uploaded", 2}}}
	if err := r.validate(sizes); err != nil {
		t.Fatal(err)
	}
	for _, a := range []asset{{2, "a", "uploaded", 1}, {2, "b", "starter", 2}, {2, "b", "uploaded", 3}, {2, "c", "uploaded", 2}} {
		r.Assets[1] = a
		if r.validate(sizes) == nil {
			t.Errorf("accepted %+v", a)
		}
	}
	r.Assets[1] = asset{2, "b", "uploaded", 2}
	r.Prerelease = &pre
	if r.validate(sizes) == nil {
		t.Fatal("accepted prerelease")
	}
}

func TestBuildManifestRejectsChangedBytes(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := dir.Close(); err != nil {
			t.Error(err)
		}
	})
	write := func(name string, data []byte) {
		t.Helper()
		if err := dir.WriteFile(name, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var sums strings.Builder
	for _, platform := range []string{"darwin_amd64", "darwin_arm64", "linux_amd64", "linux_arm64"} {
		name := "pmo_" + platform + ".tar.gz"
		data := []byte(platform)
		write(name, data)
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(data), name)
	}
	manifest := []byte(sums.String())
	digest := fmt.Sprintf("%x", sha256.Sum256(manifest))
	write("checksums.txt", manifest)
	if _, err := archiveSizes(dir, digest); err != nil {
		t.Fatal(err)
	}
	for _, change := range [][]byte{nil, []byte("linux_amd64"), make([]byte, maxArchive+1)} {
		write("pmo_linux_arm64.tar.gz", change)
		if _, err := archiveSizes(dir, digest); err == nil {
			t.Error("changed package passed")
		}
	}
}
