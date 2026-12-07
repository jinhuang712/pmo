package synth_test

import (
	"bytes"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/synth"
)

func TestLargeStoreHasTheSizeOfARealProject(t *testing.T) {
	data := synth.Store(synth.Large)
	if !bytes.Equal(data, synth.Store(synth.Large)) {
		t.Fatal("the same spec must give the same bytes")
	}
	m, err := store.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, it := range m.Items {
		kinds[it.Kind]++
	}
	if len(m.Items) != synth.Large.Items || kinds["doc"] != synth.Large.Docs || kinds["module"] != synth.Large.Modules {
		t.Errorf("items %d, kinds %v", len(m.Items), kinds)
	}
	if size := len(data); size < 6<<20 || size > 10<<20 {
		t.Errorf("the store is %d bytes, about 8 MB is wanted", size)
	}
	x, err := index.Build(m, preset.V1)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	if ps, err := x.Problems(); err != nil || len(ps) != 0 {
		t.Errorf("the store holds problems: %v %v", err, ps[:min(3, len(ps))])
	}
}
