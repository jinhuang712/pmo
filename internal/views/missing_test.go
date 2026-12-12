package views

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

func TestCountRowMissingAsksTheFieldsOfWork(t *testing.T) {
	p := preset.V1
	var m MissingSummary
	countRowMissing(&m, index.Row{Kind: "issue", Status: "idea"}, p.WorkKinds(), p.ClassKinds())
	if m.Priority != 1 || m.Class != 1 || m.Tags != 1 {
		t.Errorf("an issue with no fields: %+v", m)
	}
	if len(MissingFields) != 5 {
		t.Errorf("the fields of --missing: %v", MissingFields)
	}
}
