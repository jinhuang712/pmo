package views

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheAlbumTakesPicturesOnly(t *testing.T) {
	dir := t.TempDir()
	png := "\x89PNG\r\n\x1a\n"
	for name, data := range map[string]string{
		"look.png": png, "secret.png": "password=1", "notes.md": png, "big.png": png + strings.Repeat("x", maxPicture),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a := &album{dir: dir}
	got := a.files([]string{"look.png", "secret.png", "notes.md", "big.png", "gone.png"}, nil)
	if got[0].Src != "data:image/png;base64,iVBORw0KGgo=" || got[0].Size != "" {
		t.Errorf("a picture comes with its bytes: %+v", got[0])
	}
	for i, size := range []string{"10 B", "8 B", "2.0 MB", "missing"} {
		if f := got[i+1]; f.Src != "" || f.Size != size {
			t.Errorf("%s: %q, want no bytes and the size %q", f.Name, f.Size, size)
		}
	}
	a.shown = map[string]string{}
	body := "![a](../look.png) [![b](../look.png)](x) ![c](../../look.png) ![d](/look.png) ![e](https://example.com/look.png) ![f](../secret.png)"
	if got := a.inBody(body, "docs"); len(got) != 1 || got["../look.png"] != "look.png" || len(a.shown) != 1 {
		t.Errorf("a body shows the pictures of the project only: %v, %d taken in", got, len(a.shown))
	}
	a.taken = maxPictures
	if f := a.file("look.png"); f.Src != "" {
		t.Error("a full album takes no more")
	}
}

func TestAlbumListsHTMLWithoutEmbeddingIt(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"Built.HTML", "draft.htm"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("prototype"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a := &album{dir: dir}
	got := a.files([]string{"Built.HTML", "draft.htm", "gone.html"}, map[string]string{"Built.HTML": "built", "gone.html": "exploration"})
	want := []pageFile{
		{Name: "Built.HTML", Path: "Built.HTML", Size: "9 B", Role: "built", HTML: true},
		{Name: "draft.htm", Path: "draft.htm", Size: "9 B", HTML: true},
		{Name: "gone.html", Path: "gone.html", Size: "missing", Role: "exploration", HTML: true},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("file = %+v, want %+v", got[i], want[i])
		}
	}
}

// A picture is told by how its bytes start, for the four kinds that a name can say, and nothing else is one.
func TestPictureTypeReadsTheFirstBytes(t *testing.T) {
	for data, want := range map[string]string{
		"\x89PNG\r\n\x1a\nrest": "image/png", "\xff\xd8\xff\xe0rest": "image/jpeg", "GIF87a..": "image/gif", "GIF89a..": "image/gif",
		"RIFF\x10\x00\x00\x00WEBPVP8 rest": "image/webp",
		"RIFF\x10\x00\x00\x00WAVEfmt ":     "", "BM\x00\x00": "", "<svg xmlns=": "", "password=1": "", "\x89PNG": "", "": "",
	} {
		if got := pictureType([]byte(data)); got != want {
			t.Errorf("pictureType(%q) = %q, want %q", data, got, want)
		}
	}
}
