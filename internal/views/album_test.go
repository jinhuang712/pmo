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
	got := a.files([]string{"look.png", "secret.png", "notes.md", "big.png", "gone.png"})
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
