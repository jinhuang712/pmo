package store_test

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/synth"
)

func BenchmarkParseLarge(b *testing.B) {
	data := synth.Store(synth.Large)
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for range b.N {
		if _, err := store.Parse(data); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBytesLarge(b *testing.B) {
	m, err := store.Parse(synth.Store(synth.Large))
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for range b.N {
		_ = m.Bytes()
	}
}
