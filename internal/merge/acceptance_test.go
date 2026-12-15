package merge

import (
	"slices"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

var (
	mustPassLink   = preset.V1.PassLink
	verifiedStatus = preset.V1.DoneStatus
)

const (
	passedResult = "met"
	missedResult = "missed"
)

func TestAcceptanceMergeConflictAndControls(t *testing.T) {
	for _, form := range []string{"text", "packed"} {
		t.Run(form, func(t *testing.T) {
			testAcceptanceDirections(t, form)
			testAcceptanceAlreadyAcceptedInBase(t, form)
			testAcceptanceUnrelatedWordingClean(t, form)
			testAcceptanceMeasureClearsProof(t, form)
			testAcceptanceCritSideKeepsValidRun(t, form)
			testAcceptanceAtomicCritObsOverwritesMissed(t, form)
			testAcceptanceBothChangedTarget(t, form)
		})
	}
}

func testAcceptanceDirections(t *testing.T, form string) {
	t.Helper()
	b := makeAcceptanceModel(form)
	tight := b.Copy()
	tight.Items["ev"].Target = "50 ms"

	runSide := b.Copy()
	evRun := runSide.Items["ev"]
	evRun.Value, evRun.Result, evRun.Proof = "80 ms", passedResult, "bench-80"
	cp1 := runSide.Items["cp1"]
	cp1.Status, cp1.Proof = verifiedStatus, "done-cp1"
	cp1.SetLinkValue(store.Link{Type: mustPassLink, Target: "ev"}, store.ResultKey, passedResult)

	for _, dir := range []struct {
		name         string
		ours, theirs *store.Model
	}{
		{"tight-into-run", runSide, tight},
		{"run-into-tight", tight, runSide},
	} {
		t.Run(dir.name, func(t *testing.T) {
			out, cs := runModelMerge(t, b, dir.ours, dir.theirs, form)
			if len(cs) != 1 || cs[0].ID != "ev" || cs[0].Field != "acceptance" {
				t.Fatalf("conflicts = %+v, want single acceptance conflict on ev", cs)
			}
			for _, want := range []string{"100 ms", "50 ms", "80 ms", "cp1"} {
				if !strings.Contains(cs[0].Note, want) {
					t.Errorf("conflict note lacks %q: %s", want, cs[0].Note)
				}
			}
			assertMergedAcceptanceState(t, out)
		})
	}
}

func assertMergedAcceptanceState(t *testing.T, out *store.Model) {
	t.Helper()
	ev := out.Items["ev"]
	if ev.Target != "50 ms" || ev.Value != "80 ms" || ev.Proof != "bench-80" || ev.Result != "" {
		t.Errorf("merged ev = %+v, want target=50ms value=80ms proof=bench-80 result empty", ev)
	}
	if res := out.Items["cp1"].LinkValue(store.Link{Type: mustPassLink, Target: "ev"}, store.ResultKey); res != "" {
		t.Errorf("cp1 must-pass result = %q, want empty", res)
	}
	if out.Items["cp2"].Status != "agreed" {
		t.Errorf("unrelated cp2 status = %q, want agreed", out.Items["cp2"].Status)
	}
}

func testAcceptanceAlreadyAcceptedInBase(t *testing.T, form string) {
	t.Helper()
	b := makeAcceptedAcceptanceModel(form)
	tight := b.Copy()
	tight.Items["ev"].Target = "50 ms"
	tight.Items["ev"].Result = ""

	acc := b.Copy()
	cp2 := acc.Items["cp2"]
	cp2.Status, cp2.Proof = verifiedStatus, "done-cp2"
	cp2.SetLinkValue(store.Link{Type: mustPassLink, Target: "ev"}, store.ResultKey, passedResult)

	out, cs := runModelMerge(t, b, tight, acc, form)
	if len(cs) != 1 || cs[0].Field != "acceptance" {
		t.Fatalf("conflicts = %+v, want acceptance conflict", cs)
	}
	if res := out.Items["cp1"].LinkValue(store.Link{Type: mustPassLink, Target: "ev"}, store.ResultKey); res != passedResult {
		t.Errorf("historical cp1 link result = %q, want %q", res, passedResult)
	}
	if res := out.Items["cp2"].LinkValue(store.Link{Type: mustPassLink, Target: "ev"}, store.ResultKey); res != "" {
		t.Errorf("new cp2 link result = %q, want empty", res)
	}
}

func testAcceptanceUnrelatedWordingClean(t *testing.T, form string) {
	t.Helper()
	b := makeAcceptanceModel(form)
	tight := b.Copy()
	tight.Items["ev"].Target = "50 ms"

	wording := b.Copy()
	wording.Items["ev"].Summary = "Measures checkout latency"
	wording.Items["cp2"].Body = "Clarified wording only."

	out, cs := runModelMerge(t, b, tight, wording, form)
	if len(cs) != 0 {
		t.Fatalf("control merge should be clean, got %+v", cs)
	}
	if out.Items["ev"].Target != "50 ms" || out.Items["ev"].Summary != "Measures checkout latency" {
		t.Errorf("control merge lost change: %+v", out.Items["ev"])
	}
}

func testAcceptanceMeasureClearsProof(t *testing.T, form string) {
	t.Helper()
	b := makeAcceptanceModel(form)
	b.Items["ev"].Class = "measure"
	tight := b.Copy()
	tight.Items["ev"].Target = "below 10 ms"

	runSide := b.Copy()
	runSide.Items["ev"].Value = "50 ms"
	runSide.Items["ev"].Proof = "measure-run"
	runSide.Items["cp1"].Status = verifiedStatus
	runSide.Items["cp1"].SetLinkValue(store.Link{Type: mustPassLink, Target: "ev"}, store.ResultKey, passedResult)

	out, cs := runModelMerge(t, b, runSide, tight, form)
	if len(cs) != 1 || cs[0].Field != "acceptance" {
		t.Fatalf("measure conflicts = %+v, want acceptance conflict", cs)
	}
	if out.Items["ev"].Proof != "" || out.Items["ev"].Result != "" {
		t.Errorf("measure merge kept stale proof/result: %+v", out.Items["ev"])
	}
	if res := out.Items["cp1"].LinkValue(store.Link{Type: mustPassLink, Target: "ev"}, store.ResultKey); res != "" {
		t.Errorf("measure merge kept cp1 link result %q", res)
	}
}

func testAcceptanceCritSideKeepsValidRun(t *testing.T, form string) {
	t.Helper()
	b := makeAcceptanceModel(form)
	critRun := b.Copy()
	critRun.Items["ev"].Target = "< 200 ms"
	critRun.Items["ev"].Value = "150 ms"
	critRun.Items["ev"].Result = passedResult
	critRun.Items["ev"].Proof = "new-bench"

	accSide := b.Copy()
	accSide.Items["cp1"].Status = verifiedStatus
	accSide.Items["cp1"].Proof = "done-cp1"
	accSide.Items["cp1"].SetLinkValue(store.Link{Type: mustPassLink, Target: "ev"}, store.ResultKey, passedResult)

	for _, dir := range []struct{ ours, theirs *store.Model }{{critRun, accSide}, {accSide, critRun}} {
		out, cs := runModelMerge(t, b, dir.ours, dir.theirs, form)
		if len(cs) != 1 || cs[0].Field != "acceptance" {
			t.Fatalf("conflicts = %+v, want acceptance conflict", cs)
		}
		if out.Items["ev"].Result != passedResult || out.Items["ev"].Proof != "new-bench" {
			t.Errorf("crit side lost its new valid run: %+v", out.Items["ev"])
		}
		if res := out.Items["cp1"].LinkValue(store.Link{Type: mustPassLink, Target: "ev"}, store.ResultKey); res != "" {
			t.Errorf("stale cp1 acceptance not cleared: %q", res)
		}
	}
}

func testAcceptanceAtomicCritObsOverwritesMissed(t *testing.T, form string) {
	t.Helper()
	b := makeAcceptanceModel(form)
	b.Items["ev"].Value = "120 ms"
	b.Items["ev"].Result = missedResult
	b.Items["ev"].Proof = "base-p"

	critMissed := b.Copy()
	critMissed.Items["ev"].Target = "50 ms"
	critMissed.Items["ev"].Value = "70 ms"
	critMissed.Items["ev"].Result = missedResult
	critMissed.Items["ev"].Proof = "crit-p"

	oldMet := b.Copy()
	oldMet.Items["ev"].Value = "80 ms"
	oldMet.Items["ev"].Result = passedResult
	oldMet.Items["ev"].Proof = "old-p"
	oldMet.Items["cp2"].Status = verifiedStatus
	oldMet.Items["cp2"].SetLinkValue(store.Link{Type: mustPassLink, Target: "ev"}, store.ResultKey, passedResult)

	for _, dir := range []struct{ ours, theirs *store.Model }{{critMissed, oldMet}, {oldMet, critMissed}} {
		out, cs := runModelMerge(t, b, dir.ours, dir.theirs, form)
		if len(cs) == 0 {
			t.Fatal("expected acceptance conflict")
		}
		ev := out.Items["ev"]
		if ev.Target != "50 ms" || ev.Value != "70 ms" || ev.Result != missedResult || ev.Proof != "crit-p" {
			t.Errorf("atomic crit obs broken: %+v", ev)
		}
		if res := out.Items["cp2"].LinkValue(store.Link{Type: "must-pass", Target: "ev"}, store.ResultKey); res != "" {
			t.Errorf("stale cp2 link result not cleared: %q", res)
		}
	}
}

func testAcceptanceBothChangedTarget(t *testing.T, form string) {
	t.Helper()
	b := makeAcceptanceModel(form)
	sideA := b.Copy()
	sideA.Items["ev"].Target = "50 ms"

	sideB := b.Copy()
	sideB.Items["ev"].Target = "80 ms"
	sideB.Items["ev"].Value = "75 ms"
	sideB.Items["ev"].Result = passedResult
	sideB.Items["ev"].Proof = "run-75"
	sideB.Items["cp1"].Status = verifiedStatus
	sideB.Items["cp1"].SetLinkValue(store.Link{Type: mustPassLink, Target: "ev"}, store.ResultKey, passedResult)

	for _, dir := range []struct {
		name         string
		ours, theirs *store.Model
	}{
		{"tight-into-run", sideB, sideA},
		{"run-into-tight", sideA, sideB},
	} {
		t.Run(dir.name, func(t *testing.T) {
			out, cs := runModelMerge(t, b, dir.ours, dir.theirs, form)
			assertDualTargetConflict(t, out, cs, "cp1")
		})
	}

	sideC := b.Copy()
	sideC.Items["ev"].Target = "50 ms"
	sideC.Items["ev"].Value = "45 ms"
	sideC.Items["ev"].Result = passedResult
	sideC.Items["ev"].Proof = "run-45"
	sideC.Items["cp2"].Status = verifiedStatus
	sideC.Items["cp2"].SetLinkValue(store.Link{Type: mustPassLink, Target: "ev"}, store.ResultKey, passedResult)
	outBoth, csBoth := runModelMerge(t, b, sideB, sideC, form)
	assertDualTargetConflict(t, outBoth, csBoth, "cp1", "cp2")

	sideClean := b.Copy()
	sideClean.Items["ev"].Target = "80 ms"
	outCtrl, csCtrl := runModelMerge(t, b, sideA, sideClean, form)
	if len(csCtrl) != 1 || csCtrl[0].Field != "target" {
		t.Fatalf("both-changed-target control without runs = %+v, want single target conflict", csCtrl)
	}
	if outCtrl.Items["ev"].Target != "50 ms" {
		t.Errorf("control target = %q, want 50 ms", outCtrl.Items["ev"].Target)
	}
}

func assertDualTargetConflict(t *testing.T, out *store.Model, cs []Conflict, clearedIDs ...string) {
	t.Helper()
	var hasTarget bool
	var acc *Conflict
	for i := range cs {
		switch cs[i].Field {
		case "target":
			hasTarget = true
		case "acceptance":
			acc = &cs[i]
		}
	}
	if !hasTarget || acc == nil {
		t.Fatalf("dual-target merge missing target or acceptance conflict: %+v", cs)
	}
	for _, id := range clearedIDs {
		if !strings.Contains(acc.Note, id) {
			t.Errorf("acceptance conflict note missing %s: %s", id, acc.Note)
		}
		if res := out.Items[id].LinkValue(store.Link{Type: mustPassLink, Target: "ev"}, store.ResultKey); res != "" {
			t.Errorf("both-changed-target left %s link result %q", id, res)
		}
	}
	if out.Items["ev"].Result != "" {
		t.Errorf("both-changed-target left eval result %q", out.Items["ev"].Result)
	}
}

func makeAcceptanceModel(form string) *store.Model {
	m := store.New()
	m.Version = store.FormatVersion
	ev := &store.Item{ID: "ev", Kind: "eval", Title: "Latency", Class: "threshold", Target: "100 ms", Rank: "a0"}
	cp1 := &store.Item{ID: "cp1", Kind: "checkpoint", Title: "CP 1", Status: "agreed", Rank: "a1", Links: []store.Link{{Type: mustPassLink, Target: "ev"}}}
	cp2 := &store.Item{ID: "cp2", Kind: "checkpoint", Title: "CP 2", Status: "agreed", Rank: "a2", Links: []store.Link{{Type: mustPassLink, Target: "ev"}}}
	m.Put(ev)
	m.Put(cp1)
	m.Put(cp2)
	if form == "packed" {
		m.Pack()
	}
	return m
}

func makeAcceptedAcceptanceModel(form string) *store.Model {
	m := makeAcceptanceModel("text")
	ev := m.Items["ev"]
	ev.Value, ev.Result, ev.Proof = "80 ms", passedResult, "base-run"
	cp1 := m.Items["cp1"]
	cp1.Status, cp1.Proof = verifiedStatus, "done-cp1"
	cp1.SetLinkValue(store.Link{Type: mustPassLink, Target: "ev"}, store.ResultKey, passedResult)
	if form == "packed" {
		m.Pack()
	}
	return m
}

func runModelMerge(t *testing.T, b, o, th *store.Model, form string) (*store.Model, []Conflict) {
	t.Helper()
	bb, err := b.File()
	if err != nil {
		t.Fatal(err)
	}
	ob, err := o.File()
	if err != nil {
		t.Fatal(err)
	}
	tb, err := th.File()
	if err != nil {
		t.Fatal(err)
	}
	outBytes, cs, err := Merge(bb, ob, tb)
	if err != nil {
		t.Fatal(err)
	}
	out, err := store.Parse(outBytes)
	if err != nil {
		t.Fatal(err)
	}
	if gotPacked := store.IsPacked(outBytes); gotPacked != (form == "packed") {
		t.Errorf("packed = %v, want %v", gotPacked, form == "packed")
	}
	slices.SortFunc(cs, func(a, b Conflict) int { return strings.Compare(a.ID+a.Field, b.ID+b.Field) })
	return out, cs
}

func TestFormat1HeldAcceptanceConflictsWithChangedCriterion(t *testing.T) {
	base := makeAcceptanceModel("text")
	base.Version = 1
	base.Items["ev"].Value, base.Items["ev"].Result, base.Items["ev"].Proof = "80 ms", passedResult, "base-run"

	tight := base.Copy()
	tight.Items["ev"].Target = "50 ms"

	held := base.Copy()
	held.Items["cp1"].Status = "on-hold"
	held.Items["cp1"].From = verifiedStatus
	held.Items["cp1"].Proof = "done-cp1"

	for _, tc := range []struct {
		name         string
		ours, theirs *store.Model
	}{
		{"tight-into-held", held, tight},
		{"held-into-tight", tight, held},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, cs := runModelMerge(t, base, tc.ours, tc.theirs, "text")
			if len(cs) != 1 || cs[0].ID != "ev" || cs[0].Field != "acceptance" || !strings.Contains(cs[0].Note, "cp1") {
				t.Fatalf("format-1 held acceptance conflicts = %+v, want acceptance naming cp1", cs)
			}
		})
	}
}
