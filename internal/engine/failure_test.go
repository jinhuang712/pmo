package engine

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/pack"
	"github.com/jinhuang712/pmo/internal/store"
)

// A failure is classified by its type, through the errors that say it in other words.
func TestDescribeClassifiesByTypeThroughWrapping(t *testing.T) {
	refusal := &Refusal{Broken: []Problem{{ID: "a", Message: "m"}}}
	for _, c := range []struct {
		name string
		err  error
		code string
	}{
		{"not found", fail("link: %w", &index.ResolveError{Ref: "x"}), CodeNotFound},
		{"ambiguous", fail("%w", &index.ResolveError{Ref: "x", Ambiguous: true}), CodeAmbiguous},
		{"refused", fmt.Errorf("step: %w", refusal), CodeRefused},
		{"damaged", fail("%w", fmt.Errorf("project.pmo: %w", &pack.FormatError{Part: "header", Msg: "cut short"})), CodeDamaged},
		{"unmerged", failBecause(ErrUnmerged, "unmerged"), CodeUnmerged},
		{"no store", fail("%w", store.ErrNoStore), CodeNoStore},
		{"usage", usageErr("bad"), CodeUsage},
		{"other", fail("it broke"), CodeFailed},
		{"text only", errors.New("no item has the ID \"x\""), CodeFailed},
	} {
		if got := Describe(c.err).Code; got != c.code {
			t.Errorf("%s: code %q, want %q", c.name, got, c.code)
		}
	}
	if f := Describe(refusal); len(f.Refused) != 1 || f.Message != "refused: a: m" {
		t.Errorf("refusal: %+v", f)
	}
}
