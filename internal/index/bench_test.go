package index

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/synth"
)

func BenchmarkBuildLarge(b *testing.B) {
	m, err := store.Parse(synth.Store(synth.Large))
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for range b.N {
		x, err := Build(m, preset.V1)
		if err != nil {
			b.Fatal(err)
		}
		x.Close()
	}
}
