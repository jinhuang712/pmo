package views

import (
	"slices"
	"testing"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

func baseEvidenceModel() *store.Model {
	m := store.New()
	m.Version = store.FormatVersion
	m.Put(&store.Item{ID: "app", Kind: "module", Title: "App", Rank: "a"})
	m.Put(&store.Item{ID: "other", Kind: "module", Title: "Other", Rank: "b"})
	m.Put(&store.Item{ID: "obj", Kind: "objective", Title: "Quality", Parent: "app", Rank: "a"})
	return m
}

func standingDutyFixture() (*store.Model, HistorySource) {
	cur := baseEvidenceModel()
	cur.Put(&store.Item{ID: "feat", Kind: "feature", Title: "CLI feature", Parent: "app", Status: "verified", Proof: "TestF", Scopes: []string{"internal/cli"}, Rank: "b"})
	cur.Put(&store.Item{ID: "cp-verified", Kind: "checkpoint", Title: "Shipped", Parent: "app", Status: "verified", Proof: "TestC", Rank: "c", Links: []store.Link{{Type: "delivers", Target: "feat"}}})
	cur.Put(&store.Item{ID: "cp-open", Kind: "checkpoint", Title: "Open", Parent: "app", Status: "building", Rank: "d"})
	cur.Put(&store.Item{ID: "cp-reopened", Kind: "checkpoint", Title: "Reopened", Parent: "app", Status: "building", Rank: "e"})
	cur.Put(&store.Item{ID: "ts-at", Kind: "taskset", Title: "Applied at close", Parent: "app", On: []string{"checkpoint"}, Scopes: []string{"internal/cli"}, Rank: "f"})
	cur.Put(&store.Item{ID: "ts-added", Kind: "taskset", Title: "Added later", Parent: "app", On: []string{"checkpoint"}, Rank: "g"})
	cur.Put(&store.Item{ID: "ts-gained-on", Kind: "taskset", Title: "Gained on later", Parent: "app", On: []string{"checkpoint"}, Rank: "h"})
	cur.Put(&store.Item{ID: "ts-broadened", Kind: "taskset", Title: "Broadened scope", Parent: "app", On: []string{"checkpoint"}, Rank: "i"})
	cur.Put(&store.Item{ID: "ts-renamed", Kind: "taskset", Title: "Renamed standing", Parent: "app", Was: []string{"ts-old-name"}, On: []string{"checkpoint"}, Rank: "j"})

	atClose := baseEvidenceModel()
	atClose.Put(&store.Item{ID: "feat", Kind: "feature", Title: "CLI feature", Parent: "app", Status: "verified", Proof: "TestF", Scopes: []string{"internal/cli"}, Rank: "b"})
	atClose.Put(&store.Item{ID: "cp-verified", Kind: "checkpoint", Title: "Shipped", Parent: "app", Status: "verified", Proof: "TestC", Rank: "c", Links: []store.Link{{Type: "delivers", Target: "feat"}}})
	atClose.Put(&store.Item{ID: "ts-at", Kind: "taskset", Title: "Applied at close", Parent: "app", On: []string{"checkpoint"}, Scopes: []string{"internal/cli"}, Rank: "f"})
	atClose.Put(&store.Item{ID: "ts-gained-on", Kind: "taskset", Title: "Gained on later", Parent: "app", On: []string{"bug"}, Rank: "h"})
	atClose.Put(&store.Item{ID: "ts-broadened", Kind: "taskset", Title: "Broadened scope", Parent: "app", On: []string{"checkpoint"}, Scopes: []string{"internal/docs"}, Rank: "i"})
	atClose.Put(&store.Item{ID: "ts-old-name", Kind: "taskset", Title: "Renamed standing", Parent: "other", On: []string{"checkpoint"}, Rank: "j"})

	times := map[string]*history.Times{
		"cp-verified": {Moves: []history.Move{{Status: "building", At: 100, Commit: "c1"}, {Status: "verified", At: 200, Commit: "c2"}}},
		"cp-open":     {Moves: []history.Move{{Status: "building", At: 150, Commit: "c1"}}},
		"cp-reopened": {Moves: []history.Move{{Status: "verified", At: 120, Commit: "c1"}, {Status: "building", At: 300, Commit: "c3"}}},
	}
	return cur, HistorySource{
		Times:  func() map[string]*history.Times { return times },
		Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c2": atClose} },
	}
}

func TestStandingDutyDistinguishesAtAfterAndUnavailable(t *testing.T) {
	cur, src := standingDutyFixture()
	x := buildIndex(t, cur)
	got, err := ReadinessOf(x, preset.V1, []string{"cp-verified", "cp-open", "cp-reopened"}, src)
	if err != nil {
		t.Fatal(err)
	}
	wantWhy := map[string]string{
		"ts-at": string(DutyAtAcceptance), "ts-added": string(DutyAfterAcceptance),
		"ts-gained-on": string(DutyAfterAcceptance), "ts-broadened": string(DutyAfterAcceptance),
		"ts-renamed": string(DutyAfterAcceptance),
	}
	for _, g := range got[0].Gaps {
		if g.Gap == GapTaskset && g.Why != wantWhy[g.ID] {
			t.Errorf("verified gap %s why = %q, want %q", g.ID, g.Why, wantWhy[g.ID])
		}
	}
	for _, r := range got[1:] {
		for _, g := range r.Gaps {
			if g.Gap == GapTaskset && g.Why != "" {
				t.Errorf("open/reopened %s gap %s had why %q, want empty", r.ID, g.ID, g.Why)
			}
		}
	}
}

func TestRemindersReadAcceptanceCommitsTogether(t *testing.T) {
	cur, src := evalEvidenceFixture()
	var batches [][]string
	read := src.Stores
	src.Stores = func(commits []string) map[string]*store.Model {
		batches = append(batches, slices.Clone(commits))
		return read(commits)
	}
	rems, err := Reminders(buildIndex(t, cur), preset.V1, Folder{Dir: t.TempDir()}, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(batches) != 1 || !slices.Equal(batches[0], []string{"c1", "c2"}) {
		t.Fatalf("acceptance reads = %v, want one batch of the two distinct commits", batches)
	}
	for _, rem := range rems {
		if rem.Text == "an eval that must pass regressed after verification" {
			if !slices.Equal(rem.IDs, []string{"cp1", "cp2"}) {
				t.Errorf("regressions = %v", rem.IDs)
			}
			return
		}
	}
	t.Error("missing regression reminder")
}

func TestFailedBatchKeepsReadableEvidence(t *testing.T) {
	cur, src := evalEvidenceFixture()
	read := src.Stores
	src.Stores = func(commits []string) map[string]*store.Model {
		if len(commits) != 1 || commits[0] != "c1" {
			return nil
		}
		return read(commits)
	}
	got, err := ReadinessOf(buildIndex(t, cur), preset.V1, []string{"cp1", "cp2"}, src)
	if err != nil {
		t.Fatal(err)
	}
	assertEvidenceMatch(t, got[0], wantEv{true, "80 ms", "140 ms", "met"})
	if e := got[1].Evidence; len(e) != 1 || e[0].Available || e[0].Accepted != nil {
		t.Fatalf("unreadable commit: %+v", e)
	}
}

func TestStandingDutyRemindersIgnoreAfterAcceptanceAndMarkUnavailable(t *testing.T) {
	cur, src := standingDutyFixture()
	x := buildIndex(t, cur)
	if got := unpassedReminderIDs(t, x, src); !slices.Equal(got, []string{"cp-verified"}) {
		t.Fatalf("expected cp-verified reminded while ts-at applies, got %v", got)
	}

	cur.Items["cp-verified"].Links = append(cur.Items["cp-verified"].Links, store.Link{Type: "must-pass", Target: "ts-at"})
	cur.Items["cp-verified"].SetLinkValue(store.Link{Type: "must-pass", Target: "ts-at"}, store.ResultKey, "met")
	xOnlyLater := buildIndex(t, cur)
	if got := unpassedReminderIDs(t, xOnlyLater, src); len(got) > 0 {
		t.Errorf("after-acceptance tasksets faulted cp-verified as past omission: %v", got)
	}

	noHist, err := ReadinessOf(xOnlyLater, preset.V1, []string{"cp-verified"}, HistorySource{})
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range noHist[0].Gaps {
		if g.Gap == GapTaskset && g.Why != string(DutyHistoryUnavailable) {
			t.Errorf("non-git verified gap %s why = %q, want %s", g.ID, g.Why, DutyHistoryUnavailable)
		}
	}

	uncommSrc := HistorySource{
		Times: func() map[string]*history.Times {
			return map[string]*history.Times{"cp-verified": {Moves: []history.Move{{Status: "verified", At: 200, Commit: ""}}}}
		},
	}
	uncomm, err := ReadinessOf(xOnlyLater, preset.V1, []string{"cp-verified"}, uncommSrc)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range uncomm[0].Gaps {
		if g.Gap == GapTaskset && g.Why != string(DutyHistoryUnavailable) {
			t.Errorf("uncommitted verified gap %s why = %q, want %s", g.ID, g.Why, DutyHistoryUnavailable)
		}
	}
}

func unpassedReminderIDs(t *testing.T, x *index.Index, src HistorySource) []string {
	t.Helper()
	rems, err := Reminders(x, preset.V1, Folder{Dir: t.TempDir()}, src)
	if err != nil {
		t.Fatal(err)
	}
	for _, rm := range rems {
		if rm.Text == "verified while a required taskset has not passed" {
			return rm.IDs
		}
	}
	return nil
}
