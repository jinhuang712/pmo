package views

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jinhuang712/pmo/internal/render"
)

// How much of the pictures the page takes in. A page that is sent to someone has to stay small enough to send.
const (
	maxPicture  = 2 * 1024 * 1024
	maxPictures = 16 * 1024 * 1024
)

// pageFile is a file that hangs on an item. A picture comes with its bytes, and any other file with its size.
type pageFile struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Src  string `json:"src,omitempty"`
	Size string `json:"size,omitempty"`
}

// album takes the pictures of the items into the page, until it is full.
type album struct {
	dir   string // the folder of the store
	taken int
	shown map[string]string // the pictures that bodies show, by their path from the store
}

// bodyPicture finds a picture in a body, such as ![How it works](images/flow.png).
var bodyPicture = regexp.MustCompile(`!\[[^\]\n]*\]\(([^)\s]+)\)`)

// inBody takes in the pictures that a body shows, and gives the path of each one by the address the body has for it.
// folder is where the doc of the body lies. A picture outside the folder of the store is left out.
func (a *album) inBody(body, folder string) map[string]string {
	out := map[string]string{}
	for _, m := range bodyPicture.FindAllStringSubmatch(body, -1) {
		p := path.Join(folder, m[1])
		if !filepath.IsLocal(p) {
			continue
		}
		if a.shown[p] == "" {
			a.shown[p] = a.file(p).Src
		}
		if a.shown[p] == "" {
			delete(a.shown, p)
			continue
		}
		out[m[1]] = p
	}
	return out
}

func (a *album) files(paths []string) []pageFile {
	out := []pageFile{}
	for _, p := range paths {
		out = append(out, a.file(p))
	}
	return out
}

func (a *album) file(p string) pageFile {
	f, full := pageFile{Name: path.Base(p), Path: p}, filepath.Join(a.dir, filepath.FromSlash(p))
	st, err := os.Stat(full)
	if err != nil || !st.Mode().IsRegular() {
		f.Size = "missing"
		return f
	}
	if f.Src = a.picture(full, int(st.Size())); f.Src == "" {
		f.Size = sizeName(st.Size())
	}
	return f
}

// picture gives the bytes of a picture as a data URL, or "" for a file that is not one or that no longer fits.
// The bytes have to be a picture too, so that a wrong name cannot carry another file into the page.
func (a *album) picture(file string, size int) string {
	if !render.IsPicture(file) || size > maxPicture || a.taken+size > maxPictures {
		return ""
	}
	data, err := os.ReadFile(filepath.Clean(file))
	if err != nil {
		return ""
	}
	typ := http.DetectContentType(data)
	if !strings.HasPrefix(typ, "image/") {
		return ""
	}
	a.taken += len(data)
	return "data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(data)
}

func sizeName(n int64) string {
	const kb, mb = 1024, 1024 * 1024
	switch {
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/mb)
	case n >= kb:
		return fmt.Sprintf("%d KB", n/kb)
	}
	return fmt.Sprintf("%d B", n)
}
