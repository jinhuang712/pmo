package views

import (
	"slices"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

func TestDeliveryGuardsDanglingAndNonEvalMustPassLinks(t *testing.T) {
	m := store.New()
	m.Version = 2
	m.Put(&store.Item{ID: "feat", Kind: "feature", Title: "Feature", Status: "agreed", Rank: "a"})
	cpDangling := &store.Item{
		ID: "cp-dangling", Kind: "checkpoint", Title: "Dangling", Status: "verified", Proof: "TestA", Rank: "b",
		Links: []store.Link{{Type: "must-pass", Target: "missing-eval"}},
	}
	cpDangling.SetLinkValue(store.Link{Type: "must-pass", Target: "missing-eval"}, store.ResultKey, "met")
	m.Put(cpDangling)
	cpNonEval := &store.Item{
		ID: "cp-noneval", Kind: "checkpoint", Title: "Non-eval", Status: "verified", Proof: "TestB", Rank: "c",
		Links: []store.Link{{Type: "must-pass", Target: "feat"}},
	}
	cpNonEval.SetLinkValue(store.Link{Type: "must-pass", Target: "feat"}, store.ResultKey, "met")
	m.Put(cpNonEval)

	atC1 := m.Copy()
	src := HistorySource{
		Times: func() map[string]*history.Times {
			return map[string]*history.Times{
				"cp-dangling": {Moves: []history.Move{{Status: "verified", Commit: "c1", Step: 1}}},
				"cp-noneval":  {Moves: []history.Move{{Status: "verified", Commit: "c1", Step: 1}}},
			}
		},
		Stores: func([]string) map[string]*store.Model { return map[string]*store.Model{"c1": atC1} },
	}
	got, err := DeliveryOf(buildIndex(t, m), preset.V1, []string{"cp-dangling", "cp-noneval"}, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, wantUnknown := range []string{"missing target", "target is not an eval"} {
		cond := got[i].Delivery.Items[0].Conditions[0]
		if got[i].Delivery.Ready || cond.Evidence != nil || cond.Review != "" || cond.Unknown != wantUnknown {
			t.Errorf("%s: Ready=%v cond=%+v, want Unknown=%q", got[i].ID, got[i].Delivery.Ready, cond, wantUnknown)
		}
	}
}

func TestDeliverySubworkKeepsItemsFromPutAwayCheckpoints(t *testing.T) {
	for _, awayStatus := range []string{"not-planned", "archived"} {
		t.Run(awayStatus, func(t *testing.T) {
			m := store.New()
			m.Version = 2
			m.Put(&store.Item{ID: "parent", Kind: "feature", Title: "Parent", Status: "verified", Proof: "TestParent", Rank: "a"})
			m.Put(&store.Item{ID: "child", Kind: "task", Title: "Child", Parent: "parent", Status: "building", Rank: "b"})
			m.Put(&store.Item{
				ID: "cp-away", Kind: "checkpoint", Title: "Away", Status: awayStatus, Rank: "c",
				Links: []store.Link{{Type: "delivers", Target: "child"}},
			})
			got, err := DeliveryOf(buildIndex(t, m), preset.V1, []string{"parent"}, HistorySource{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			obs := got[0].Delivery.Items[0].Observations
			if len(obs) != 1 || obs[0].Source != "subwork" || obs[0].ID != "child" {
				t.Fatalf("observations with %s owner = %+v, want child subwork", awayStatus, obs)
			}

			m.Put(&store.Item{
				ID: "cp-active", Kind: "checkpoint", Title: "Active", Status: "building", Rank: "d",
				Links: []store.Link{{Type: "delivers", Target: "child"}},
			})
			gotActive, err := DeliveryOf(buildIndex(t, m), preset.V1, []string{"parent"}, HistorySource{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(gotActive[0].Delivery.Items[0].Observations) != 0 {
				t.Fatalf("observations with active owner = %+v, want none", gotActive[0].Delivery.Items[0].Observations)
			}
		})
	}
}

func TestDeliveryIsNotReadyWhenWhatItNeedsIsGone(t *testing.T) {
	for _, typ := range []string{"waits-for", "delivers"} {
		t.Run(typ, func(t *testing.T) {
			m := store.New()
			m.Version = 2
			m.Put(&store.Item{
				ID: "stop", Kind: "checkpoint", Title: "Stop", Status: "building", Rank: "a",
				Links: []store.Link{{Type: typ, Target: "gone"}},
			})
			got, err := DeliveryOf(buildIndex(t, m), preset.V1, []string{"stop"}, HistorySource{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if d := got[0].Delivery; d.Ready || !strings.Contains(strings.Join(d.Items[0].Limits, "\n"), "gone") {
				t.Errorf("delivery with a missing %s target = %+v, want it not ready and the target named", typ, d)
			}
		})
	}
}

func TestDeliveryReadsTheAcceptanceOfAllItsRootsTogether(t *testing.T) {
	cur, src := evalEvidenceFixture()
	var batches [][]string
	read := src.Stores
	src.Stores = func(commits []string) map[string]*store.Model {
		batches = append(batches, slices.Clone(commits))
		return read(commits)
	}
	got, err := DeliveryOf(buildIndex(t, cur), preset.V1, []string{"cp1", "cp2"}, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(batches) != 1 || !slices.Equal(batches[0], []string{"c1", "c2"}) {
		t.Errorf("acceptance reads = %v, want one batch of the two commits", batches)
	}
	for i, want := range []string{"c1", "c2"} {
		if item := got[i].Delivery.Items[0]; item.ID != got[i].ID || item.AcceptedAt != want {
			t.Errorf("%s: first item %s accepted at %q, want itself at %s", got[i].ID, item.ID, item.AcceptedAt, want)
		}
	}
}
