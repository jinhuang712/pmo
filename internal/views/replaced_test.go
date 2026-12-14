package views

import (
	"reflect"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// A replacement follows its chain to the current guidance: through several steps, to two successors that a reader
// must settle, past a diamond that meets again, and round a loop, which it says.
func TestAReplacementFollowsItsChainToTheCurrentGuidance(t *testing.T) {
	p := preset.V1
	link := func(src, dst string) index.LinkRow { return index.LinkRow{Src: src, Type: "replaces", Dst: dst} }
	got := Replacements(p, []index.LinkRow{
		link("b", "a"), link("c", "b"), // a chain: a, then b, then c
		link("y", "x"), link("z", "x"), // two successors
		link("q", "p"), link("r", "p"), link("s", "q"), link("s", "r"), // a diamond
		link("m", "l"), link("l", "m"), // a loop
		link("k", "k"), // an item that replaces itself
		{Src: "d", Type: "shapes", Dst: "e"},
	})
	want := map[string]Replacement{
		"a": {By: []string{"b"}, Current: []string{"c"}},
		"b": {By: []string{"c"}, Current: []string{"c"}},
		"x": {By: []string{"y", "z"}, Current: []string{"y", "z"}},
		"p": {By: []string{"q", "r"}, Current: []string{"s"}},
		"q": {By: []string{"s"}, Current: []string{"s"}},
		"r": {By: []string{"s"}, Current: []string{"s"}},
		"l": {By: []string{"m"}, Current: []string{}, Loop: true},
		"m": {By: []string{"l"}, Current: []string{}, Loop: true},
		"k": {By: []string{"k"}, Current: []string{}, Loop: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}
