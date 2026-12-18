package cli

import (
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
	"github.com/jinhuang712/pmo/internal/views"
)

func TestDeliverySharesOnlyTheCurrentObservation(t *testing.T) {
	current := engine.EvalObs{Value: "slow", Proof: "latest run", Result: "missed"}
	item := func(id, check, accepted string) engine.DeliveryItem {
		ev := &engine.EvalEvidence{ID: check, Available: true, Changed: true, Now: current,
			Accepted: &engine.EvalObs{Result: "met", Proof: accepted}}
		return engine.DeliveryItem{Path: []string{"release", "ships", id}, Conditions: []engine.Condition{
			{Type: "eval", ID: check, Evidence: ev, Passed: true, Failed: true},
		}}
	}
	r := engine.Readiness{ID: "release", Delivery: &views.DeliveryAssessment{Items: []engine.DeliveryItem{
		item("first", "speed", "first run"), item("second", "speed", "second run"), item("third", "other", "third run"),
	}}}
	var out strings.Builder
	c := &call{app: &app{env: Env{Stdout: &out}}}
	for _, full := range []bool{false, true} {
		out.Reset()
		deliveryPrinter{call: c, full: full}.print(r)
		want := 2
		if full {
			want = 3
		}
		got := out.String()
		if strings.Count(got, "[proof latest run]") != want || strings.Count(got, "(missed)") != 3 ||
			!strings.Contains(got, "failed  release ships second eval speed") || !strings.Contains(got, "[proof second run]") ||
			strings.Contains(got, "same observation above") == full {
			t.Fatalf("full=%t: %s", full, got)
		}
	}
}

// The note names the one older version that wrote the docs, or the newest and those before it.
func TestOlderWritersNamesTheVersions(t *testing.T) {
	for want, by := range map[string][]string{
		"pmo 0.1.11":            {"0.1.11", "0.1.11"},
		"pmo 0.1.11 and before": {"0.1.9", "0.1.11", "0.1.9"},
		"pmo 0.1.12 and before": {"0.1.12", "0.1.11"},
	} {
		if got := olderWriters(by); got != want {
			t.Errorf("%v: %q; want %q", by, got, want)
		}
	}
}
