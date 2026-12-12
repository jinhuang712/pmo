package views

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jinhuang712/pmo/internal/render"
	"github.com/jinhuang712/pmo/internal/store"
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
	Role string `json:"role,omitempty"`
	HTML bool   `json:"html,omitempty"`
}

// album takes the pictures of the items into the page, until it is full.
type album struct {
	dir   string // the folder of the store
	taken int
	shown map[string]string // the pictures that bodies show, by their path from the store
}

// bodyPicture finds a picture in a body, such as ![How it works](images/flow.png), and one in a tag, such as
// <img src="images/flow.png">, which a doc for a code host uses to give a picture a width.
var bodyPicture = regexp.MustCompile(`!\[[^\]\n]*\]\(([^)\s]+)\)|<img\s[^>\n]*?src=["']([^"'\s>]+)["']`)

// inBody takes in the pictures that a body shows, and gives the path of each one by the address the body has for it.
// folder is where the doc of the body lies. A picture outside the folder of the store is left out.
func (a *album) inBody(body, folder string) map[string]string {
	out := map[string]string{}
	for _, m := range bodyPicture.FindAllStringSubmatch(body, -1) {
		src := m[1] + m[2]
		p := path.Join(folder, src)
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
		out[src] = p
	}
	return out
}

func (a *album) files(paths []string, roles map[string]string) []pageFile {
	out := []pageFile{}
	for _, p := range paths {
		f := a.file(p)
		f.Role = roles[p]
		out = append(out, f)
	}
	return out
}

func (a *album) file(p string) pageFile {
	f, full := pageFile{Name: path.Base(p), Path: p}, filepath.Join(a.dir, filepath.FromSlash(p))
	ext := strings.ToLower(path.Ext(p))
	f.HTML = ext == ".html" || ext == ".htm"
	st, err := os.Stat(full)
	// A file that a link leads out of the folder of the store is not read, and the page says it is missing: a page that
	// is sent to someone must not carry a picture of the machine that wrote it.
	if err != nil || !st.Mode().IsRegular() || store.Contained(a.dir, p) != nil {
		f.Size = "missing"
		return f
	}
	if !f.HTML {
		f.Src = a.picture(full, int(st.Size()))
	}
	if f.Src == "" {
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
	typ := pictureType(data)
	if typ == "" {
		return ""
	}
	a.taken += len(data)
	return "data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// pictureType names the kind of picture that the bytes start as, or "" when they are none of the four kinds that a
// name can say: PNG, JPEG, GIF and WebP. It stands in for the sniffing of net/http, which brought the whole web
// stack of Go into the program and made every command start slower.
func pictureType(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		return "image/jpeg"
	case bytes.HasPrefix(data, []byte("GIF87a")), bytes.HasPrefix(data, []byte("GIF89a")):
		return "image/gif"
	case len(data) >= 14 && string(data[:4]) == "RIFF" && string(data[8:14]) == "WEBPVP":
		return "image/webp"
	}
	return ""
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
