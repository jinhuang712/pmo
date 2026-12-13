package views

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/jinhuang712/pmo/internal/store"
)

// linkGone reports whether the body of an item links to a file, or shows one, that is not there.
func (f files) linkGone(id string) bool { return len(f.goneLinks(id)) > 0 }

// goneLinks lists the files that the body of an item links to, or shows, and that are not there, as the body writes them.
func (f files) goneLinks(id string) []string {
	var out []string
	for _, link := range store.FileLinks(f.bodies[id]) {
		if f.fileGone(id, link) {
			out = append(out, link)
		}
	}
	return out
}

// fileGone reports whether a path in the body of an item leads to no file, read from the folder of its doc. A path
// out of the folder of the store is not looked at, but in a write, where it leads to no file of the project.
func (f files) fileGone(id, link string) bool {
	p := path.Join(f.folders[id], link)
	if !filepath.IsLocal(p) {
		return f.inWrite
	}
	return !f.exists(p)
}

// exists reports whether there is a file at a path from the store: one that pmo writes, or one on disk that is no
// doc pmo has stopped writing.
func (f files) exists(p string) bool {
	if _, ok := f.keys[p]; ok {
		return true
	}
	if f.gone[p] {
		return false
	}
	_, err := os.Stat(filepath.Join(f.dir, filepath.FromSlash(p)))
	return err == nil
}

// broken reports whether a link of the body of an item leads to no file, or to no heading or anchor in it.
func (f files) broken(id string, t store.LinkTarget) bool {
	return (t.Path != "" && f.fileGone(id, t.Path)) || f.missingTargetAnchor(id, t)
}

func (f files) anchorGone(id string) bool { return len(f.goneAnchors(id)) > 0 }

// goneAnchors lists the links of the body of an item to a heading or an anchor that is not there, as "path#anchor".
func (f files) goneAnchors(id string) []string {
	var out []string
	for _, t := range store.FileLinkTargets(f.bodies[id]) {
		if f.missingTargetAnchor(id, t) {
			out = append(out, t.Path+"#"+t.Fragment)
		}
	}
	return out
}

func (f files) missingTargetAnchor(id string, t store.LinkTarget) bool {
	if t.Fragment == "" {
		return false
	}
	var anchors map[string]bool
	if t.Path == "" {
		anchors = f.sameDocAnchors(id)
	} else {
		ext := strings.ToLower(path.Ext(t.Path))
		if ext != ".md" && ext != ".markdown" {
			return false
		}
		p := path.Join(f.folders[id], t.Path)
		if !filepath.IsLocal(filepath.FromSlash(p)) {
			return false
		}
		var known bool
		anchors, known = f.anchorsForPath(p)
		if !known {
			return false
		}
	}
	return !anchors[t.Fragment] && !anchors[strings.ToLower(t.Fragment)]
}

func (f files) sameDocAnchors(id string) map[string]bool {
	if docID := f.docIDs[id]; docID != "" {
		return f.docAnchors[docID]
	}
	return store.ExtractAnchors(f.bodies[id])
}

func (f files) anchorsForPath(p string) (map[string]bool, bool) {
	if docID := f.pathToDoc[p]; docID != "" {
		return f.docAnchors[docID], true
	}
	if anchors := f.presetDocs[p]; anchors != nil {
		return anchors, true
	}
	if f.gone[p] {
		return nil, false
	}
	if store.Contained(f.dir, p) != nil {
		return nil, false
	}
	data, err := os.ReadFile(filepath.Clean(filepath.Join(f.dir, filepath.FromSlash(p))))
	if err != nil {
		return nil, false
	}
	return store.ExtractAnchors(string(data)), true
}
