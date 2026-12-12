package engine_test

import (
	"errors"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

func TestReadyListsGapsAndTakesAnItemOnce(t *testing.T) {
	e, _ := newProject(t)
	do[engine.Row](t, e, engine.Add{Kind: "feature", Title: "Alpha"})
	do[engine.Row](t, e, engine.Add{Kind: "feature", Title: "Beta", Status: "verified", Proof: "TestBeta"})
	got, err := e.Ready([]string{"alpha", "beta", "alpha"})
	if err != nil || len(got) != 2 {
		t.Fatalf("ready %+v: %v", got, err)
	}
	if got[0].Ready || len(got[0].Gaps) != 1 || got[0].Gaps[0].Gap != engine.GapProof {
		t.Errorf("alpha has no proof: %+v", got[0])
	}
	if !got[1].Ready || got[1].Gaps == nil {
		t.Errorf("beta is ready with an empty list of gaps: %+v", got[1])
	}
}

func TestReadyRefusesAKindWithNoStatus(t *testing.T) {
	e, _ := newProject(t)
	do[engine.Row](t, e, engine.Add{Kind: "design", Title: "A rule"})
	var ee *engine.Error
	if _, err := e.Ready([]string{"a-rule"}); !errors.As(err, &ee) || !ee.Usage {
		t.Errorf("a design has no status: %v", err)
	}
}
