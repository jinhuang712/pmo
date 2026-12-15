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

func evalEvidenceFixture() (*store.Model, HistorySource) {
	atC1 := baseEvidenceModel()
	atC1.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "80 ms", Result: "met", Proof: "p1", Rank: "b"})
	atC1.Put(&store.Item{ID: "qual", Kind: "eval", Title: "Quality", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "140 ms", Result: "missed", Proof: "p1", Rank: "c"})
	atC1.Put(&store.Item{ID: "crit", Kind: "eval", Title: "Criterion", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "80 ms", Result: "met", Proof: "p1", Rank: "d"})
	atC1.Put(&store.Item{ID: "cp1", Kind: "checkpoint", Title: "CP 1", Parent: "app", Status: "verified", Proof: "T1", Rank: "e", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})
	atC1.Put(&store.Item{ID: "cp-fail-pass", Kind: "checkpoint", Title: "cp-fail-pass", Parent: "app", Status: "verified", Proof: "T3", Rank: "g", Links: []store.Link{{Type: "must-pass", Target: "qual"}}})
	atC1.Put(&store.Item{ID: "cp-pass-pass", Kind: "checkpoint", Title: "cp-pass-pass", Parent: "app", Status: "verified", Proof: "T4", Rank: "h", Links: []store.Link{{Type: "must-pass", Target: "crit"}}})

	atC2 := baseEvidenceModel()
	atC2.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "99 ms", Result: "met", Proof: "p2", Rank: "b"})
	atC2.Put(&store.Item{ID: "cp2", Kind: "checkpoint", Title: "CP 2", Parent: "app", Status: "verified", Proof: "T2", Rank: "f", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})

	cur := baseEvidenceModel()
	cur.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "140 ms", Result: "missed", Proof: "p3", Rank: "b"})
	cur.Put(&store.Item{ID: "qual", Kind: "eval", Title: "Quality", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "80 ms", Result: "met", Proof: "p2", Rank: "c"})
	cur.Put(&store.Item{ID: "crit", Kind: "eval", Title: "Criterion", Parent: "obj", Class: "threshold", Target: "< 200 ms", Value: "150 ms", Result: "met", Proof: "p2", Rank: "d"})
	for _, spec := range []struct{ id, evalID, res, proof string }{
		{"cp1", "lat", "met", "T1"},
		{"cp2", "lat", "met", "T2"},
		{"cp-fail-pass", "qual", "missed", "T3"},
		{"cp-pass-pass", "crit", "met", "T4"},
		{"cp-uncommitted", "lat", "met", "T5"},
	} {
		it := &store.Item{ID: spec.id, Kind: "checkpoint", Title: spec.id, Parent: "app", Status: "verified", Proof: spec.proof, Rank: spec.id}
		it.Links = []store.Link{{Type: "must-pass", Target: spec.evalID}}
		it.SetLinkValue(store.Link{Type: "must-pass", Target: spec.evalID}, store.ResultKey, spec.res)
		cur.Put(it)
	}

	times := map[string]*history.Times{
		"cp1":            {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1"}}},
		"cp2":            {Moves: []history.Move{{Status: "verified", At: 200, Commit: "c2"}}},
		"cp-fail-pass":   {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1"}}},
		"cp-pass-pass":   {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1"}}},
		"cp-uncommitted": {Moves: []history.Move{{Status: "verified", At: 300, Commit: ""}}},
	}
	return cur, HistorySource{
		Times:  func() map[string]*history.Times { return times },
		Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": atC1, "c2": atC2} },
	}
}

type wantEv struct {
	avail  bool
	accVal string
	nowVal string
	res    string
}

func assertEvidenceMatch(t *testing.T, r Readiness, w wantEv) {
	t.Helper()
	if len(r.Evidence) != 1 || !r.Evidence[0].Changed {
		t.Fatalf("%s evidence = %+v, want 1 changed", r.ID, r.Evidence)
	}
	ev := r.Evidence[0]
	if ev.Available != w.avail || ev.Result != w.res || ev.Now.Value != w.nowVal {
		t.Fatalf("%s evidence = %+v", r.ID, ev)
	}
	if w.avail && (ev.Accepted == nil || ev.Accepted.Value != w.accVal) {
		t.Fatalf("%s accepted = %+v, want %q", r.ID, ev.Accepted, w.accVal)
	}
	if !w.avail && ev.Accepted != nil {
		t.Fatalf("%s expected nil Accepted, got %+v", r.ID, ev.Accepted)
	}
}

func TestEvalEvidenceSeparatesAcceptedFromLaterChanges(t *testing.T) {
	cur, src := evalEvidenceFixture()
	cur.Put(&store.Item{ID: "cp-open", Kind: "checkpoint", Title: "open", Parent: "app", Status: "building", Rank: "z", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})
	x := buildIndex(t, cur)
	got, err := ReadinessOf(x, preset.V1, []string{"cp1", "cp2", "cp-fail-pass", "cp-pass-pass", "cp-uncommitted", "cp-open"}, src)
	if err != nil {
		t.Fatal(err)
	}
	assertEvidenceMatch(t, got[0], wantEv{true, "80 ms", "140 ms", "met"})
	assertEvidenceMatch(t, got[1], wantEv{true, "99 ms", "140 ms", "met"})
	assertEvidenceMatch(t, got[2], wantEv{true, "140 ms", "80 ms", "missed"})
	assertEvidenceMatch(t, got[3], wantEv{true, "80 ms", "150 ms", "met"})
	assertEvidenceMatch(t, got[4], wantEv{false, "", "140 ms", "met"})
	if len(got[5].Evidence) != 0 {
		t.Errorf("open item should not show historical evidence: %+v", got[5].Evidence)
	}
	if got[0].Evidence[0].Accepted.Proof != "p1" || got[0].Evidence[0].Now.Proof != "p3" {
		t.Errorf("proof omitted from evidence: %+v", got[0].Evidence[0])
	}

	noGit, err := ReadinessOf(x, preset.V1, []string{"cp1", "cp-pass-pass", "cp-open"}, HistorySource{})
	if err != nil {
		t.Fatal(err)
	}
	assertEvidenceMatch(t, noGit[0], wantEv{false, "", "140 ms", "met"})
	if len(noGit[1].Evidence) != 1 || noGit[1].Evidence[0].Available || noGit[1].Evidence[0].Changed {
		t.Errorf("verified non-git pass should disclose unavailable history: %+v", noGit[1].Evidence)
	}
	if len(noGit[2].Evidence) != 0 {
		t.Errorf("open non-git item should emit no historical evidence: %+v", noGit[2].Evidence)
	}
}

func TestHoldResumeAndReopenEvidence(t *testing.T) {
	c1 := baseEvidenceModel()
	c1.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "50 ms", Result: "met", Proof: "p1", Rank: "b"})
	c1.Put(&store.Item{ID: "cp-held", Kind: "checkpoint", Title: "Held", Parent: "app", Status: "verified", Proof: "T1", Rank: "c", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})
	c1.Put(&store.Item{ID: "cp-linked-later", Kind: "checkpoint", Title: "Linked later", Parent: "app", Status: "verified", Proof: "T1", Rank: "e"})

	cur := baseEvidenceModel()
	cur.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "95 ms", Result: "met", Proof: "p3", Rank: "b"})
	cur.Put(&store.Item{ID: "ts-hold", Kind: "taskset", Title: "Added during hold", Parent: "app", On: []string{"checkpoint"}, Rank: "z"})
	held := &store.Item{ID: "cp-held", Kind: "checkpoint", Title: "Held", Parent: "app", Status: "verified", Proof: "T1", Rank: "c", Links: []store.Link{{Type: "must-pass", Target: "lat"}}}
	held.SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "met")
	cur.Put(held)
	cur.Put(&store.Item{ID: "cp-linked-later", Kind: "checkpoint", Title: "Linked later", Parent: "app", Status: "verified", Proof: "T1", Rank: "e", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})
	cur.Put(&store.Item{ID: "cp-reopened", Kind: "checkpoint", Title: "Reopened", Parent: "app", Status: "building", Rank: "d", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})

	times := map[string]*history.Times{
		"cp-held": {Moves: []history.Move{
			{Status: "verified", At: 100, Commit: "c1", Proof: "T1"},
			{Status: "on-hold", At: 200, Commit: "c2", Proof: "T1"},
			{Status: "verified", At: 300, Commit: "c3", Proof: "T1"},
		}},
		"cp-linked-later": {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1"}}},
		"cp-reopened":     {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1"}, {Status: "building", At: 250, Commit: "c2"}}},
	}
	src := HistorySource{
		Times:  func() map[string]*history.Times { return times },
		Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": c1} },
	}
	got, err := ReadinessOf(buildIndex(t, cur), preset.V1, []string{"cp-held", "cp-reopened", "cp-linked-later"}, src)
	if err != nil {
		t.Fatal(err)
	}
	assertEvidenceMatch(t, got[0], wantEv{true, "50 ms", "95 ms", "met"})
	if len(got[0].Gaps) != 1 || got[0].Gaps[0].Why != string(DutyAfterAcceptance) {
		t.Errorf("hold resume standing gap = %+v, want after-acceptance", got[0].Gaps)
	}
	if len(got[1].Evidence) != 0 {
		t.Errorf("reopened item leaked historical accepted evidence: %+v", got[1].Evidence)
	}
	if len(got[2].Evidence) != 1 || got[2].Evidence[0].Available || got[2].Evidence[0].Accepted != nil {
		t.Errorf("eval linked after acceptance must stay unavailable: %+v", got[2].Evidence)
	}
}

func TestSameCommitReverifyUsesProofChange(t *testing.T) {
	c3 := baseEvidenceModel()
	c3.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "60 ms", Result: "met", Proof: "p2", Rank: "b"})
	c3.Put(&store.Item{ID: "cp", Kind: "checkpoint", Title: "CP", Parent: "app", Status: "verified", Proof: "T2", Rank: "c", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})

	cur := c3.Copy()
	cur.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "met")
	times := map[string]*history.Times{
		"cp": {Moves: []history.Move{
			{Status: "verified", At: 100, Commit: "c1", Proof: "T1"},
			{Status: "on-hold", At: 200, Commit: "c2", Proof: "T1"},
			{Status: "verified", At: 300, Commit: "c3", Proof: "T2"},
		}},
	}
	src := HistorySource{
		Times:  func() map[string]*history.Times { return times },
		Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c3": c3} },
	}
	got, err := ReadinessOf(buildIndex(t, cur), preset.V1, []string{"cp"}, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(got[0].Evidence) != 0 {
		t.Errorf("same-commit re-verify with new proof matched wrong earlier commit: %+v", got[0].Evidence)
	}
}
