package views

import (
	"reflect"
	"testing"
	"testing/fstest"
)

func TestUnattachedPrototypesSkipIndexesAssetsAndHeldFiles(t *testing.T) {
	files := fstest.MapFS{
		"base.html":         {},
		"index.html":        {},
		"assets/img.html":   {},
		"part/assets/z.htm": {},
		"part/kept.htm":     {},
		"part/extra.HTM":    {},
		"part/note.txt":     {},
		"spaced name.html":  {},
	}
	held := map[string]bool{"proto/base.html": true, "proto/part/kept.htm": true}
	got := unattachedPrototypes(files, "proto", held)
	if want := []string{"proto/part/extra.HTM", "proto/spaced name.html"}; !reflect.DeepEqual(got, want) {
		t.Errorf("unattached = %v, want %v", got, want)
	}
}
