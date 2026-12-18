package views

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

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
	if len(got[4].Evidence) != 1 || got[4].Evidence[0].Available || got[4].Evidence[0].Changed || got[4].Evidence[0].Result != "" || got[4].Evidence[0].Now.Value != "140 ms" {
		t.Errorf("uncommitted acceptance = %+v, want unavailable without outcome", got[4].Evidence)
	}
	if e := got[5].Evidence; len(e) != 1 || e[0].Accepted != nil || e[0].Context != "unconfirmed" || e[0].Now.Proof != "p3" {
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
	if noGit[0].Evidence[0].Context != "saved" {
		t.Errorf("non-git context = %q, want saved", noGit[0].Evidence[0].Context)
	}
	if len(noGit[1].Evidence) != 1 || noGit[1].Evidence[0].Available || noGit[1].Evidence[0].Changed {
		t.Errorf("verified non-git pass should disclose unavailable history: %+v", noGit[1].Evidence)
	}
	if e := noGit[2].Evidence; len(e) != 1 || e[0].Accepted != nil || e[0].Context != "unconfirmed" || e[0].Now.Proof != "p3" {
		t.Errorf("open non-git item should emit no historical evidence: %+v", noGit[2].Evidence)
	}
}

func TestUncommittedPassAndUnavailableEditedLink(t *testing.T) {
	c1 := baseEvidenceModel()
	c1.Put(&store.Item{ID: "crit", Kind: "eval", Title: "Crit", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "140 ms", Result: "missed", Proof: "p1", Rank: "b"})
	c1.Put(&store.Item{ID: "cp-badlink", Kind: "checkpoint", Title: "BadLink", Parent: "app", Status: "verified", Proof: "T1", Rank: "c", Links: []store.Link{{Type: "must-pass", Target: "crit"}}})
	c1.Items["cp-badlink"].SetLinkValue(store.Link{Type: "must-pass", Target: "crit"}, store.ResultKey, "met")

	cur := c1.Copy()
	cur.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Lat", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "95 ms", Result: "met", Proof: "p2", Rank: "d"})
	cur.Put(&store.Item{ID: "cp-uncomm", Kind: "checkpoint", Title: "Uncomm", Parent: "app", Status: "verified", Proof: "T2", Rank: "e", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})
	cur.Items["cp-uncomm"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "met")
	cur.Items["cp-badlink"].SetLinkValue(store.Link{Type: "must-pass", Target: "crit"}, store.ResultKey, "missed")

	times := map[string]*history.Times{
		"cp-badlink": {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1", Step: 1}}},
		"cp-uncomm":  {Moves: []history.Move{{Status: "verified", At: 200, Commit: "", Proof: "T2", Step: 2}}},
	}
	src := HistorySource{
		Times:  func() map[string]*history.Times { return times },
		Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": c1} },
	}
	got, err := ReadinessOf(buildIndex(t, cur), preset.V1, []string{"cp-uncomm", "cp-badlink"}, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(got[0].Evidence) != 1 || got[0].Evidence[0].Available || got[0].Evidence[0].Changed || got[0].Evidence[0].Result != "" || got[0].Evidence[0].Now.Value != "95 ms" {
		t.Errorf("uncommitted passing run = %+v, want available=false result='' now=95ms", got[0].Evidence)
	}
	if len(got[1].Evidence) != 1 || got[1].Evidence[0].Available || !got[1].Evidence[0].Changed || got[1].Evidence[0].Result != "met" {
		t.Errorf("contradictory unavailable edited link = %+v, want available=false changed=true result=met", got[1].Evidence)
	}
}

func TestHoldResumeReopenAndLateLinkEvidence(t *testing.T) {
	c1 := baseEvidenceModel()
	c1.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "50 ms", Result: "met", Proof: "p1", Rank: "b"})
	c1.Put(&store.Item{ID: "cp-held", Kind: "checkpoint", Title: "Held", Parent: "app", Status: "verified", Proof: "T1", Rank: "c", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})
	c1.Put(&store.Item{ID: "cp-linked-later", Kind: "checkpoint", Title: "Linked later", Parent: "app", Status: "verified", Proof: "T1", Rank: "e"})

	c2 := c1.Copy()
	c2.Items["lat"].Value, c2.Items["lat"].Proof = "95 ms", "p2"
	c2.Put(&store.Item{ID: "ts-before-edit", Kind: "taskset", Title: "Added before proof edit", Parent: "app", On: []string{"checkpoint"}, Rank: "y"})

	c3 := c2.Copy()
	c3.Items["cp-held"].Proof = "T1-edited"

	cur := baseEvidenceModel()
	cur.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "95 ms", Result: "met", Proof: "p2", Rank: "b"})
	cur.Put(&store.Item{ID: "ts-before-edit", Kind: "taskset", Title: "Added before proof edit", Parent: "app", On: []string{"checkpoint"}, Rank: "y"})
	cur.Put(&store.Item{ID: "ts-hold", Kind: "taskset", Title: "Added during hold", Parent: "app", On: []string{"checkpoint"}, Rank: "z"})
	held := &store.Item{ID: "cp-held", Kind: "checkpoint", Title: "Held", Parent: "app", Status: "verified", Proof: "T1-edited", Rank: "c", Links: []store.Link{{Type: "must-pass", Target: "lat"}}}
	held.SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "met")
	cur.Put(held)
	late := &store.Item{ID: "cp-linked-later", Kind: "checkpoint", Title: "Linked later", Parent: "app", Status: "verified", Proof: "T1", Rank: "e", Links: []store.Link{{Type: "must-pass", Target: "lat"}}}
	late.SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "met")
	cur.Put(late)
	cur.Put(&store.Item{ID: "cp-reopened", Kind: "checkpoint", Title: "Reopened", Parent: "app", Status: "building", Rank: "d", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})

	times := map[string]*history.Times{
		"cp-held": {
			Moves:      []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1", Step: 1}, {Status: "on-hold", At: 200, Commit: "c4", Proof: "T1-edited", Step: 4}, {Status: "verified", At: 300, Commit: "c5", Proof: "T1-edited", Step: 5}},
			ProofMoves: []history.Move{{Status: "verified", At: 150, Commit: "c3", Proof: "T1-edited", Step: 3}},
		},
		"cp-linked-later": {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1", Step: 1}}},
		"cp-reopened":     {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1", Step: 1}, {Status: "building", At: 250, Commit: "c4", Step: 4}}},
	}
	src := HistorySource{
		Times:  func() map[string]*history.Times { return times },
		Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": c1, "c2": c2, "c3": c3} },
	}
	got, err := ReadinessOf(buildIndex(t, cur), preset.V1, []string{"cp-held", "cp-reopened", "cp-linked-later"}, src)
	if err != nil {
		t.Fatal(err)
	}
	assertEvidenceMatch(t, got[0], wantEv{true, "50 ms", "95 ms", "met"})
	if len(got[0].Gaps) != 2 || got[0].Gaps[0].Why != string(DutyAfterAcceptance) || got[0].Gaps[1].Why != string(DutyAfterAcceptance) {
		t.Errorf("hold resume after proof edit gaps = %+v, want 2 after-acceptance duties", got[0].Gaps)
	}
	if e := got[1].Evidence; len(e) != 1 || e[0].Accepted != nil || e[0].Context != "unconfirmed" || e[0].Now.Proof != "p2" {
		t.Errorf("reopened checkpoint must confirm the current observation: %+v", e)
	}
	if len(got[2].Evidence) != 1 || got[2].Evidence[0].Context != "late-link" || got[2].Evidence[0].Available {
		t.Errorf("late-linked eval context = %+v, want context=late-link available=false", got[2].Evidence)
	}
}

func TestSameCommitReverifyAndProofWording(t *testing.T) {
	c1 := baseEvidenceModel()
	c1.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "50 ms", Result: "met", Proof: "p1", Rank: "b"})
	c1.Put(&store.Item{ID: "cp", Kind: "checkpoint", Title: "CP", Parent: "app", Status: "verified", Proof: "T1", Rank: "c", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})
	c1.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "met")

	c2SameStatus := c1.Copy()
	c2SameStatus.Items["lat"].Value, c2SameStatus.Items["lat"].Proof = "60 ms", "p2"
	c2SameStatus.Items["cp"].Proof = "T2"

	srcSame := HistorySource{
		Times: func() map[string]*history.Times {
			return map[string]*history.Times{
				"cp": {
					Moves:      []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1", Step: 1}},
					ProofMoves: []history.Move{{Status: "verified", At: 200, Commit: "c2", Proof: "T2", Step: 2}},
				},
			}
		},
		Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": c1, "c2": c2SameStatus} },
	}
	got, err := ReadinessOf(buildIndex(t, c2SameStatus.Copy()), preset.V1, []string{"cp"}, srcSame)
	if err != nil {
		t.Fatal(err)
	}
	assertEvidenceMatch(t, got[0], wantEv{true, "50 ms", "60 ms", "met"})

	srcReopen := HistorySource{
		Times: func() map[string]*history.Times {
			return map[string]*history.Times{
				"cp": {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1", Step: 1}, {Status: "building", At: 150, Commit: "c2b", Step: 2}, {Status: "verified", At: 200, Commit: "c2", Proof: "T2", Step: 3}}},
			}
		},
		Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": c1, "c2": c2SameStatus} },
	}
	gotReopen, err := ReadinessOf(buildIndex(t, c2SameStatus.Copy()), preset.V1, []string{"cp"}, srcReopen)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotReopen[0].Evidence) != 0 {
		t.Errorf("committed reopen then reverify should accept c2 (60 ms): %+v", gotReopen[0].Evidence)
	}
}

func TestProofWordingPreservesAcceptance(t *testing.T) {
	c1 := baseEvidenceModel()
	c1.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "50 ms", Result: "met", Proof: "p1", Rank: "b"})
	c1.Put(&store.Item{ID: "cp", Kind: "checkpoint", Title: "CP", Parent: "app", Status: "verified", Proof: "T1", Rank: "c", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})

	c2Word := c1.Copy()
	c2Word.Items["cp"].Proof = "T1-worded"
	c2Missed := c1.Copy()
	c2Missed.Items["lat"].Value, c2Missed.Items["lat"].Result, c2Missed.Items["lat"].Proof = "140 ms", "missed", "p-fail"
	c2Missed.Items["cp"].Proof = "T1-worded"

	curFail := c1.Copy()
	curFail.Items["lat"].Value, curFail.Items["lat"].Result, curFail.Items["lat"].Proof = "120 ms", "missed", "p3"
	curFail.Items["cp"].Proof = "T1-worded"
	curFail.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "met")

	for name, c2 := range map[string]*store.Model{"plain-reword": c2Word, "reword-with-missed-eval": c2Missed} {
		t.Run(name, func(t *testing.T) {
			src := HistorySource{
				Times: func() map[string]*history.Times {
					return map[string]*history.Times{
						"cp": {
							Moves:      []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1", Step: 1}},
							ProofMoves: []history.Move{{Status: "verified", At: 200, Commit: "c2", Proof: "T1-worded", Step: 2}},
						},
					}
				},
				Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": c1, "c2": c2} },
			}
			res, err := ReadinessOf(buildIndex(t, curFail), preset.V1, []string{"cp"}, src)
			if err != nil {
				t.Fatal(err)
			}
			assertEvidenceMatch(t, res[0], wantEv{true, "50 ms", "120 ms", "met"})
		})
	}
}

func TestAcceptanceUsesCommitOrderNotAuthorDate(t *testing.T) {
	c1 := baseEvidenceModel()
	c1.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "50 ms", Result: "met", Proof: "p1", Rank: "b"})
	c1.Put(&store.Item{ID: "cp", Kind: "checkpoint", Title: "CP", Parent: "app", Status: "verified", Proof: "T1", Rank: "c", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})

	c2 := c1.Copy()
	c2.Items["cp"].Proof = "T1-worded"

	c4 := c1.Copy()
	c4.Items["lat"].Value, c4.Items["lat"].Proof = "95 ms", "p2"
	c4.Items["cp"].Proof = "T2"
	c4.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "met")

	cur := c4.Copy()
	cur.Items["lat"].Value, cur.Items["lat"].Result, cur.Items["lat"].Proof = "120 ms", "missed", "p3"

	for _, pmAt := range []int64{100, 500} {
		times := map[string]*history.Times{
			"cp": {
				Moves:      []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1", Step: 1}, {Status: "building", At: 100, Commit: "c3", Step: 3}, {Status: "verified", At: 100, Commit: "c4", Proof: "T2", Step: 4}},
				ProofMoves: []history.Move{{Status: "verified", At: pmAt, Commit: "c2", Proof: "T1-worded", Step: 2}},
			},
		}
		src := HistorySource{
			Times:  func() map[string]*history.Times { return times },
			Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": c1, "c2": c2, "c4": c4} },
		}
		got, err := ReadinessOf(buildIndex(t, cur), preset.V1, []string{"cp"}, src)
		if err != nil {
			t.Fatal(err)
		}
		assertEvidenceMatch(t, got[0], wantEv{true, "95 ms", "120 ms", "met"})
	}
}

func TestProofWordingSweepPreservesAcceptance(t *testing.T) {
	c1 := baseEvidenceModel()
	c1.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "80 ms", Result: "met", Proof: "run-1", Rank: "b"})
	c1.Put(&store.Item{ID: "cp", Kind: "checkpoint", Title: "CP", Parent: "app", Status: "verified", Proof: "T1", Rank: "c", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})
	c1.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "met")

	c2 := c1.Copy()
	c2.Items["lat"].Value, c2.Items["lat"].Proof = "95 ms", "run-2"
	c2.Put(&store.Item{ID: "ts-later", Kind: "taskset", Title: "Later duty", Parent: "app", On: []string{"checkpoint"}, Rank: "z"})

	c3 := c2.Copy()
	c3.Items["lat"].Proof = "run-2-worded"
	c3.Items["cp"].Proof = "T1-worded"

	for name, commit := range map[string]string{"committed": "c3", "working-tree": ""} {
		t.Run(name, func(t *testing.T) {
			src := HistorySource{
				Times: func() map[string]*history.Times {
					return map[string]*history.Times{
						"cp": {
							Moves:      []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1", Step: 1}},
							ProofMoves: []history.Move{{Status: "verified", At: 300, Commit: commit, Proof: "T1-worded", Step: 3}},
						},
					}
				},
				Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": c1, "c2": c2, "c3": c3} },
			}
			got, err := ReadinessOf(buildIndex(t, c3.Copy()), preset.V1, []string{"cp"}, src)
			if err != nil {
				t.Fatal(err)
			}
			assertEvidenceMatch(t, got[0], wantEv{true, "80 ms", "95 ms", "met"})
			if len(got[0].Gaps) != 1 || got[0].Gaps[0].ID != "ts-later" || got[0].Gaps[0].Why != string(DutyAfterAcceptance) {
				t.Errorf("wording sweep gaps = %+v, want ts-later after-acceptance", got[0].Gaps)
			}
		})
	}
}

func TestMultiEvalPartialRemeasurePreservesAcceptance(t *testing.T) {
	c1 := baseEvidenceModel()
	c1.Put(&store.Item{ID: "ev1", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "80 ms", Result: "met", Proof: "run-1", Rank: "b"})
	c1.Put(&store.Item{ID: "ev2", Kind: "eval", Title: "Memory", Parent: "obj", Class: "threshold", Target: "< 100 MB", Value: "20 MB", Result: "met", Proof: "mem-1", Rank: "c"})
	c1.Put(&store.Item{ID: "cp", Kind: "checkpoint", Title: "CP", Parent: "app", Status: "verified", Proof: "T1", Rank: "d", Links: []store.Link{{Type: "must-pass", Target: "ev1"}, {Type: "must-pass", Target: "ev2"}}})
	c1.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "ev1"}, store.ResultKey, "met")
	c1.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "ev2"}, store.ResultKey, "met")

	c2 := c1.Copy()
	c2.Items["ev1"].Value, c2.Items["ev1"].Result, c2.Items["ev1"].Proof = "140 ms", "missed", "run-2"
	c3 := c2.Copy()
	c3.Items["ev2"].Value, c3.Items["ev2"].Proof = "15 MB", "mem-2"
	c3.Items["cp"].Proof = "T1-worded"

	src := HistorySource{
		Times: func() map[string]*history.Times {
			return map[string]*history.Times{
				"cp": {
					Moves:      []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1", Step: 1}},
					ProofMoves: []history.Move{{Status: "verified", At: 300, Commit: "c3", Proof: "T1-worded", Step: 3}},
				},
			}
		},
		Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": c1, "c2": c2, "c3": c3} },
	}
	got, err := ReadinessOf(buildIndex(t, c3), preset.V1, []string{"cp"}, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(got[0].Evidence) != 2 || !got[0].Evidence[0].Available || got[0].Evidence[0].Accepted.Value != "80 ms" || got[0].Evidence[0].Now.Value != "140 ms" {
		t.Errorf("multi-eval partial re-measure evidence = %+v", got[0].Evidence)
	}
}

func TestLoosenedTargetWithProofEditPreservesAcceptance(t *testing.T) {
	c1 := baseEvidenceModel()
	c1.Put(&store.Item{ID: "ev1", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "80 ms", Result: "met", Proof: "run-1", Rank: "b"})
	c1.Put(&store.Item{ID: "cp", Kind: "checkpoint", Title: "CP", Parent: "app", Status: "verified", Proof: "T1", Rank: "c", Links: []store.Link{{Type: "must-pass", Target: "ev1"}}})
	c1.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "ev1"}, store.ResultKey, "met")

	c2 := c1.Copy()
	c2.Items["ev1"].Value, c2.Items["ev1"].Result, c2.Items["ev1"].Proof = "140 ms", "missed", "run-2"
	c3 := c2.Copy()
	c3.Items["ev1"].Target, c3.Items["ev1"].Result = "< 200 ms", "met"
	c3.Items["cp"].Proof = "T1-worded"

	src := HistorySource{
		Times: func() map[string]*history.Times {
			return map[string]*history.Times{
				"cp": {
					Moves:      []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1", Step: 1}},
					ProofMoves: []history.Move{{Status: "verified", At: 300, Commit: "c3", Proof: "T1-worded", Step: 3}},
				},
			}
		},
		Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": c1, "c2": c2, "c3": c3} },
	}
	got, err := ReadinessOf(buildIndex(t, c3), preset.V1, []string{"cp"}, src)
	if err != nil {
		t.Fatal(err)
	}
	assertEvidenceMatch(t, got[0], wantEv{true, "80 ms", "140 ms", "met"})
	if got[0].Evidence[0].Accepted.Target != "< 100 ms" || got[0].Evidence[0].Now.Target != "< 200 ms" {
		t.Errorf("loosened target evidence = %+v", got[0].Evidence[0])
	}
}

func TestLoosenedEvalWithOtherRemeasurePreservesAcceptance(t *testing.T) {
	c1 := baseEvidenceModel()
	c1.Put(&store.Item{ID: "ev1", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "80 ms", Result: "met", Proof: "run-1", Rank: "b"})
	c1.Put(&store.Item{ID: "ev2", Kind: "eval", Title: "Memory", Parent: "obj", Class: "threshold", Target: "< 100 MB", Value: "20 MB", Result: "met", Proof: "mem-1", Rank: "c"})
	c1.Put(&store.Item{ID: "cp", Kind: "checkpoint", Title: "CP", Parent: "app", Status: "verified", Proof: "T1", Rank: "d", Links: []store.Link{{Type: "must-pass", Target: "ev1"}, {Type: "must-pass", Target: "ev2"}}})
	c1.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "ev1"}, store.ResultKey, "met")
	c1.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "ev2"}, store.ResultKey, "met")

	cur := c1.Copy()
	cur.Items["ev1"].Target, cur.Items["ev1"].Value, cur.Items["ev1"].Result, cur.Items["ev1"].Proof = "< 200 ms", "210 ms", "missed", "run-3"
	cur.Items["ev2"].Value, cur.Items["ev2"].Proof = "15 MB", "mem-2"
	cur.Items["cp"].Proof = "T1-worded"

	src := HistorySource{
		Times: func() map[string]*history.Times {
			return map[string]*history.Times{
				"cp": {
					Moves:      []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1", Step: 1}},
					ProofMoves: []history.Move{{Status: "verified", At: 300, Commit: "c3", Proof: "T1-worded", Step: 3}},
				},
			}
		},
		Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": c1} },
	}
	got, err := ReadinessOf(buildIndex(t, cur), preset.V1, []string{"cp"}, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(got[0].Evidence) != 2 || got[0].Evidence[0].Accepted.Value != "80 ms" || got[0].Evidence[0].Accepted.Target != "< 100 ms" || got[0].Evidence[0].Now.Value != "210 ms" {
		t.Errorf("loosened + other remeasure evidence = %+v", got[0].Evidence)
	}
}

func TestEvalRunAndProofEditKeepsStandingDutyAfterAcceptance(t *testing.T) {
	c1 := baseEvidenceModel()
	c1.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "80 ms", Result: "met", Proof: "run-1", Rank: "b"})
	c1.Put(&store.Item{ID: "cp", Kind: "checkpoint", Title: "CP", Parent: "app", Status: "verified", Proof: "T1", Rank: "c", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})
	c1.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "met")

	cur := c1.Copy()
	cur.Put(&store.Item{ID: "ts-later", Kind: "taskset", Title: "Later duty", Parent: "app", On: []string{"checkpoint"}, Rank: "z"})
	cur.Items["lat"].Value, cur.Items["lat"].Proof = "95 ms", "run-2"
	cur.Items["cp"].Proof = "T1-worded"

	src := HistorySource{
		Times: func() map[string]*history.Times {
			return map[string]*history.Times{
				"cp": {
					Moves:      []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1", Step: 1}},
					ProofMoves: []history.Move{{Status: "verified", At: 300, Commit: "c3", Proof: "T1-worded", Step: 3}},
				},
			}
		},
		Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": c1} },
	}
	got, err := ReadinessOf(buildIndex(t, cur), preset.V1, []string{"cp"}, src)
	if err != nil {
		t.Fatal(err)
	}
	assertEvidenceMatch(t, got[0], wantEv{true, "80 ms", "95 ms", "met"})
	if len(got[0].Gaps) != 1 || got[0].Gaps[0].ID != "ts-later" || got[0].Gaps[0].Why != string(DutyAfterAcceptance) {
		t.Errorf("eval run + proof edit gaps = %+v, want ts-later after-acceptance", got[0].Gaps)
	}
}

func TestCurrentLinkResultEditPreservesHistoricalPass(t *testing.T) {
	c1 := baseEvidenceModel()
	c1.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "80 ms", Result: "met", Proof: "run-1", Rank: "b"})
	c1.Put(&store.Item{ID: "cp", Kind: "checkpoint", Title: "CP", Parent: "app", Status: "verified", Proof: "T1", Rank: "c", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})
	c1.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "met")

	for _, name := range []string{"link-only-edited", "link-edited-with-failed-eval"} {
		t.Run(name, func(t *testing.T) {
			cur := c1.Copy()
			cur.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "missed")
			wantNow := "80 ms"
			if name == "link-edited-with-failed-eval" {
				cur.Items["lat"].Value, cur.Items["lat"].Result, cur.Items["lat"].Proof = "140 ms", "missed", "run-2"
				wantNow = "140 ms"
			}
			src := HistorySource{
				Times: func() map[string]*history.Times {
					return map[string]*history.Times{"cp": {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1", Step: 1}}}}
				},
				Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": c1} },
			}
			got, err := ReadinessOf(buildIndex(t, cur), preset.V1, []string{"cp"}, src)
			if err != nil {
				t.Fatal(err)
			}
			assertEvidenceMatch(t, got[0], wantEv{true, "80 ms", wantNow, "met"})
		})
	}
}

func TestShallowCutWithholdsUnverifiedAcceptanceOutcome(t *testing.T) {
	c2 := baseEvidenceModel()
	c2.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "95 ms", Result: "met", Proof: "run-2", Rank: "b"})
	c2.Put(&store.Item{ID: "cp", Kind: "checkpoint", Title: "CP", Parent: "app", Status: "verified", Proof: "T1", Rank: "c", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})

	times := map[string]*history.Times{"cp": {CutStatus: "verified", CutCommit: "c2"}}
	for _, res := range []struct{ cut, now string }{{"met", "missed"}, {"missed", "met"}, {"missed", "missed"}} {
		cCut := c2.Copy()
		cCut.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, res.cut)
		cur := cCut.Copy()
		cur.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, res.now)
		src := HistorySource{
			Times:  func() map[string]*history.Times { return times },
			Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c2": cCut} },
		}
		got, err := ReadinessOf(buildIndex(t, cur), preset.V1, []string{"cp"}, src)
		if err != nil {
			t.Fatal(err)
		}
		if len(got[0].Evidence) != 1 || got[0].Evidence[0].Available || got[0].Evidence[0].Result != "" {
			t.Errorf("shallow cut (%+v) should withhold outcome, got %+v", res, got[0].Evidence)
		}
	}

	curLate := c2.Copy()
	curLate.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "met")
	cNoLink := c2.Copy()
	cNoLink.Items["cp"].Links = nil
	srcLate := HistorySource{
		Times:  func() map[string]*history.Times { return times },
		Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c2": cNoLink} },
	}
	gotLate, err := ReadinessOf(buildIndex(t, curLate), preset.V1, []string{"cp"}, srcLate)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotLate[0].Evidence) != 1 || gotLate[0].Evidence[0].Available || gotLate[0].Evidence[0].Context != "" || gotLate[0].Evidence[0].Result != "" {
		t.Errorf("shallow unlinked evidence = %+v, want unavailable without late-link guess", gotLate[0].Evidence)
	}
}

func TestHoldClearProofAndUnmeasuredEvalOutcome(t *testing.T) {
	c1 := baseEvidenceModel()
	c1.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "80 ms", Result: "met", Proof: "p1", Rank: "b"})
	c1.Put(&store.Item{ID: "cp", Kind: "checkpoint", Title: "CP", Parent: "app", Status: "verified", Proof: "T1", Rank: "c", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})
	c1.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "met")

	c4 := c1.Copy()
	c4.Put(&store.Item{ID: "ts-hold", Kind: "taskset", Title: "During hold", Parent: "app", On: []string{"checkpoint"}, Rank: "z"})
	c4.Items["lat"].Value, c4.Items["lat"].Result, c4.Items["lat"].Proof = "140 ms", "missed", "p2"
	c4.Items["cp"].Proof = ""
	c4.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "")

	cur := c4.Copy()
	cur.Items["lat"].Value, cur.Items["lat"].Result, cur.Items["lat"].Proof = "95 ms", "met", "p3"

	times := map[string]*history.Times{
		"cp": {
			Moves:      []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1", Step: 1}, {Status: "on-hold", From: "verified", At: 200, Commit: "c2", Proof: "T1", Step: 2}, {Status: "verified", At: 400, Commit: "c4", Proof: "", Step: 4}},
			ProofMoves: []history.Move{{Status: "on-hold", From: "verified", At: 300, Commit: "c3", Proof: "", Step: 3}},
		},
	}
	src := HistorySource{
		Times:  func() map[string]*history.Times { return times },
		Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": c1, "c4": c4} },
	}
	got, err := ReadinessOf(buildIndex(t, cur), preset.V1, []string{"cp"}, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(got[0].Evidence) != 1 || !got[0].Evidence[0].Available || got[0].Evidence[0].Result != "missed" || got[0].Evidence[0].Accepted == nil || got[0].Evidence[0].Accepted.Value != "140 ms" {
		t.Errorf("cleared proof hold resume = %+v, want accepted c4 140ms (not pre-hold 80ms)", got[0].Evidence)
	}
	if len(got[0].Gaps) != 1 || got[0].Gaps[0].ID != "ts-hold" || got[0].Gaps[0].Why != string(DutyAtAcceptance) {
		t.Errorf("hold clear proof resume gaps = %+v, want ts-hold at-acceptance", got[0].Gaps)
	}
	verifyUnmeasuredEvalOutcome(t, c1)
}

func verifyUnmeasuredEvalOutcome(t *testing.T, c1 *store.Model) {
	t.Helper()
	cUnmeas := c1.Copy()
	cUnmeas.Items["lat"].Target, cUnmeas.Items["lat"].Result = "< 50 ms", ""
	cUnmeas.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "")
	curFail := cUnmeas.Copy()
	curFail.Items["lat"].Value, curFail.Items["lat"].Result, curFail.Items["lat"].Proof = "165 ms", "missed", "p3"
	unmeasSrc := HistorySource{
		Times: func() map[string]*history.Times {
			return map[string]*history.Times{"cp": {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1", Step: 1}}}}
		},
		Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": cUnmeas} },
	}
	gotUnmeas, err := ReadinessOf(buildIndex(t, curFail), preset.V1, []string{"cp"}, unmeasSrc)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotUnmeas[0].Evidence) != 1 || gotUnmeas[0].Evidence[0].Available || gotUnmeas[0].Evidence[0].Result != "" {
		t.Errorf("unmeasured cleared eval at acceptance should not report missed: %+v", gotUnmeas[0].Evidence)
	}
}

func TestStandingAppliesExcludesReferencedDecisionInHistory(t *testing.T) {
	c1 := baseEvidenceModel()
	c1.Put(&store.Item{ID: "ts", Kind: "taskset", Title: "Code rule", Parent: "app", On: []string{"checkpoint"}, Scopes: []string{"internal/engine"}, Rank: "a"})
	c1.Put(&store.Item{ID: "dec", Kind: "decision", Title: "Engine choice", Parent: "app", Scopes: []string{"internal/engine"}, Rank: "b"})
	c1.Put(&store.Item{ID: "cp", Kind: "checkpoint", Title: "CP", Parent: "app", Status: "verified", Proof: "T1", Rank: "c", Links: []store.Link{{Type: "delivers", Target: "dec"}}})

	cur := c1.Copy()
	cur.Put(&store.Item{ID: "f1", Kind: "feature", Title: "Work", Parent: "app", Status: "verified", Proof: "T2", Scopes: []string{"internal/engine"}, Rank: "d"})
	cur.Items["cp"].Links = append(cur.Items["cp"].Links, store.Link{Type: "delivers", Target: "f1"})

	times := map[string]*history.Times{"cp": {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1", Proof: "T1", Step: 1}}}}
	src := HistorySource{
		Times:  func() map[string]*history.Times { return times },
		Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": c1} },
	}
	got, err := ReadinessOf(buildIndex(t, cur), preset.V1, []string{"cp"}, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(got[0].Gaps) != 1 || got[0].Gaps[0].ID != "ts" || got[0].Gaps[0].Why != string(DutyAfterAcceptance) {
		t.Errorf("decision reference falsely matched historical duty: %+v", got[0].Gaps)
	}
}

func TestCommittedAcceptanceIgnoresEditedLinkReminder(t *testing.T) {
	c1 := baseEvidenceModel()
	c1.Put(&store.Item{ID: "lat", Kind: "eval", Title: "Latency", Parent: "obj", Class: "threshold", Target: "< 100 ms", Value: "80 ms", Result: "met", Proof: "p1", Rank: "b"})
	c1.Put(&store.Item{ID: "cp", Kind: "checkpoint", Title: "CP", Parent: "app", Status: "verified", Proof: "T1", Rank: "c", Links: []store.Link{{Type: "must-pass", Target: "lat"}}})
	c1.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "met")

	cur := c1.Copy()
	cur.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "missed")

	x := buildIndex(t, cur)
	rows, _ := x.List(index.Filter{})
	links, _ := x.Links()
	r := newRoad(preset.V1, rows, links)
	ev := newEvidenceCache(x, preset.V1, r, HistorySource{
		Times: func() map[string]*history.Times {
			return map[string]*history.Times{"cp": {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1", Step: 1}}}}
		},
		Stores: func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": c1} },
	})
	if got := r.classifyEvalLink(r.byID["cp"], "lat", past{}, ev); got != evalGateOK {
		t.Errorf("live link edit on committed pass = %v, want evalGateOK", got)
	}

	curCleared := cur.Copy()
	curCleared.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "")
	rCleared, evCleared := roadAndCache(t, curCleared, map[string]*history.Times{"cp": {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1", Step: 1}}}}, map[string]*store.Model{"c1": c1})
	if got := rCleared.classifyEvalLink(rCleared.byID["cp"], "lat", past{}, evCleared); got != evalGateOK {
		t.Errorf("cleared live link on committed pass (same target) = %v, want evalGateOK", got)
	}

	curSameSec := c1.Copy()
	curSameSec.Items["cp"].SetLinkValue(store.Link{Type: "must-pass", Target: "lat"}, store.ResultKey, "")
	curSameSec.Items["lat"].Value, curSameSec.Items["lat"].Result = "140 ms", "missed"
	rSameSec, evSameSec := roadAndCache(t, curSameSec, map[string]*history.Times{"cp": {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1", Step: 1}}}}, map[string]*store.Model{"c1": c1})
	if got := rSameSec.classifyEvalLink(rSameSec.byID["cp"], "lat", past{}, evSameSec); got != evalGateRegressed {
		t.Errorf("v1 same-second regression = %v, want evalGateRegressed", got)
	}

	verifyUnmergedAndUncommittedClearedReminders(t, cur, curCleared, c1)
}

func verifyUnmergedAndUncommittedClearedReminders(t *testing.T, cur, curCleared, c1 *store.Model) {
	t.Helper()
	curTight := curCleared.Copy()
	curTight.Items["lat"].Target = "< 50 ms"
	curTight.Items["lat"].Result = ""
	rTight, evTight := roadAndCache(t, curTight, map[string]*history.Times{"cp": {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1", Step: 1}}}}, map[string]*store.Model{"c1": c1})
	if got := rTight.classifyEvalLink(rTight.byID["cp"], "lat", past{}, evTight); got != evalGateRegressed {
		t.Errorf("ordinary criterion change after pass = %v, want evalGateRegressed", got)
	}
	evTightUnmerged := newEvidenceCache(buildIndex(t, curTight), preset.V1, rTight, HistorySource{
		Times: func() map[string]*history.Times {
			return map[string]*history.Times{"cp": {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1", Step: 1}}}}
		},
		Stores:   func(_ []string) map[string]*store.Model { return map[string]*store.Model{"c1": c1} },
		Unmerged: func() bool { return true },
	})
	if got := rTight.classifyEvalLink(rTight.byID["cp"], "lat", past{}, evTightUnmerged); got != evalGateUnmetAtClosure {
		t.Errorf("unmerged criterion change with cleared link = %v, want evalGateUnmetAtClosure", got)
	}

	curSameTargetMiss := curCleared.Copy()
	curSameTargetMiss.Items["lat"].Value, curSameTargetMiss.Items["lat"].Result = "140 ms", "missed"
	rSameUnmerged, evSameUnmerged := roadAndCache(t, curSameTargetMiss, map[string]*history.Times{"cp": {Moves: []history.Move{{Status: "verified", At: 100, Commit: "c1", Step: 1}}}}, map[string]*store.Model{"c1": c1})
	evSameUnmerged.src.Unmerged = func() bool { return true }
	if got := rSameUnmerged.classifyEvalLink(rSameUnmerged.byID["cp"], "lat", past{}, evSameUnmerged); got != evalGateRegressed {
		t.Errorf("unmerged same-target regression = %v, want evalGateRegressed", got)
	}

	curUncomm := cur.Copy()
	rUncomm, evUncomm := roadAndCache(t, curUncomm, map[string]*history.Times{"cp": {Moves: []history.Move{{Status: "verified", At: 100, Step: 1}}}}, nil)
	if got := rUncomm.classifyEvalLink(rUncomm.byID["cp"], "lat", past{}, evUncomm); got != evalGateOK {
		t.Errorf("uncommitted live link edit = %v, want evalGateOK", got)
	}

	curUncommCleared := curCleared.Copy()
	curUncommCleared.Items["lat"].Value, curUncommCleared.Items["lat"].Result = "140 ms", "missed"
	rUncommClr, evUncommClr := roadAndCache(t, curUncommCleared, map[string]*history.Times{"cp": {Moves: []history.Move{{Status: "verified", At: 100, Step: 1}}}}, nil)
	if got := rUncommClr.classifyEvalLink(rUncommClr.byID["cp"], "lat", past{}, evUncommClr); got != evalGateOK {
		t.Errorf("uncommitted cleared live link = %v, want evalGateOK", got)
	}
}

func roadAndCache(t *testing.T, m *store.Model, times map[string]*history.Times, stores map[string]*store.Model) (*road, *evidenceCache) {
	t.Helper()
	x := buildIndex(t, m)
	rows, _ := x.List(index.Filter{})
	links, _ := x.Links()
	r := newRoad(preset.V1, rows, links)
	return r, newEvidenceCache(x, preset.V1, r, HistorySource{
		Times:  func() map[string]*history.Times { return times },
		Stores: func(_ []string) map[string]*store.Model { return stores },
	})
}
