package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const readinessSetup = `
add eval "Quality bar" --id qual-eval --target "all pass"
add taskset "Search suite" --id search-suite
add taskset "Cli standing" --id cli-standing --on feature --scope internal/cli
add feature "Needs eval" --id needs-eval --status building
link needs-eval must-pass qual-eval
add feature "Needs taskset" --id needs-ts --status building --proof TestTs
link needs-ts must-pass search-suite
add feature "Needs both" --id needs-both --status building --proof TestBoth
link needs-both must-pass qual-eval
link needs-both must-pass search-suite
add feature "Standing" --id standing-feat --status building --proof TestStanding --scope internal/cli
add feature "Stopper" --id stopper --status building
add feature "Held up" --id held-up --status building --proof TestHeld
link stopper blocks held-up
add feature "Ready one" --id ready-one --status building --proof TestReady
add checkpoint "Cp one" --id cp-one
add checkpoint "Cp two" --id cp-two
add feature "Done work" --id done-work --status verified --proof TestDone
link cp-one delivers ready-one
link cp-one delivers done-work
link cp-one delivers stopper
link cp-two delivers done-work
add milestone "Bridge" --id bridge
link cp-two waits-for cp-one
add release "Rel" --id rel
link rel ships cp-one
link rel ships cp-two
add checkpoint "Cp three" --id cp-three
link cp-three delivers needs-eval
link cp-three delivers needs-ts
link cp-three delivers needs-both
link cp-three delivers standing-feat
link cp-three delivers held-up
`

func readyProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	if err := os.MkdirAll(filepath.Join(p.dir, "internal", "cli"), 0o750); err != nil {
		t.Fatal(err)
	}
	p.write("internal/cli/cli.go", "package cli\n") // the scope of the standing taskset, so that check reminds of nothing
	p.pmoInOK(readinessSetup, "batch")
	return p
}

type readyJSON struct {
	ID    string `json:"id"`
	Ready bool   `json:"ready"`
	Gaps  []struct {
		Gap   string `json:"gap"`
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"gaps"`
}

func TestCheckWithIDsListsEachKindOfGap(t *testing.T) {
	t.Parallel()
	p := readyProject(t).inProcess()
	cases := []struct {
		id   string
		want []string
	}{
		{"needs-eval", []string{"needs-eval  eval  qual-eval  Quality bar", "needs-eval  proof  -  no proof yet"}},
		{"needs-ts", []string{"needs-ts  taskset  search-suite  Search suite"}},
		{"needs-both", []string{"needs-both  eval  qual-eval  Quality bar", "needs-both  taskset  search-suite  Search suite"}},
		{"standing-feat", []string{"standing-feat  taskset  cli-standing  Cli standing"}},
		{"held-up", []string{"held-up  blocked-by  stopper  Stopper"}},
		{"cp-one", []string{"cp-one  delivers  stopper  Stopper", "cp-one  delivers  ready-one  Ready one"}},
		{"cp-two", []string{"cp-two  waits-for  cp-one  Cp one"}},
		{"rel", []string{"rel  ships  cp-one  Cp one", "rel  ships  cp-two  Cp two"}},
	}
	for _, tc := range cases {
		r := p.pmo("check", tc.id)
		if r.code != 4 {
			t.Errorf("check %s: exit %d, want 4: %+v", tc.id, r.code, r)
		}
		for _, want := range tc.want {
			if !strings.Contains(r.out, want+"\n") {
				t.Errorf("check %s lacks %q:\n%s", tc.id, want, r.out)
			}
		}
		if got := strings.Count(r.out, "\n"); got != len(tc.want) && tc.id != "cp-one" {
			t.Errorf("check %s printed %d lines, want %d:\n%s", tc.id, got, len(tc.want), r.out)
		}
	}
}

func TestCheckWithIDsReadyItemExitsZero(t *testing.T) {
	t.Parallel()
	p := readyProject(t)
	r := p.pmo("check", "ready-one")
	if r.code != 0 || r.out != "ready-one  ready\n" {
		t.Errorf("ready item: %+v", r)
	}
	p.pmoOK("set", "qual-eval", "result=met", "proof=TestQual")
	if r := p.pmo("check", "needs-eval", "ready-one"); r.code != 4 || r.out != "needs-eval  proof  -  no proof yet\nready-one  ready\n" {
		t.Errorf("met eval leaves only the proof: %+v", r)
	}
	p.pmoOK("set", "needs-eval", "proof=TestNeedsEval")
	if r := p.pmo("check", "needs-eval"); r.code != 0 || r.out != "needs-eval  ready\n" {
		t.Errorf("met eval: %+v", r)
	}
}

func TestCheckWithIDsOrderDuplicatesAndErrors(t *testing.T) {
	t.Parallel()
	p := readyProject(t)
	r := p.pmo("check", "ready-one", "held-up", "ready-one")
	if r.code != 4 || r.out != "ready-one  ready\nheld-up  blocked-by  stopper  Stopper\n" {
		t.Errorf("order and duplicates: %+v", r)
	}
	if r := p.pmo("check", "no-such-item"); r.code != 1 || !failedOnly(r.out, `no item has the ID "no-such-item"`) {
		t.Errorf("unknown ID (exit 1 as everywhere): %+v", r)
	}
	if r := p.pmo("check", "ready-one", "no-such-item"); r.code != 1 || !failedOnly(r.out, `no item has the ID "no-such-item"`) {
		t.Errorf("unknown ID among others must print nothing: %+v", r)
	}
	p.pmoOK("add", "design", "A rule", "--id", "a-rule")
	if r := p.pmo("check", "a-rule"); r.code != 2 || !failedOnly(r.out, "no status") || !strings.Contains(r.err, "no status") {
		t.Errorf("kind without status: %+v", r)
	}
	// With no ID the command is the audit it was.
	if r := p.pmo("check"); r.code != 0 || r.out != "" {
		t.Errorf("plain check changed: %+v", r)
	}
}

func TestCheckWithIDsJSON(t *testing.T) {
	t.Parallel()
	p := readyProject(t).inProcess()
	var one readyJSON
	r := p.pmo("check", "held-up", "--json")
	if r.code != 4 {
		t.Fatalf("exit %d: %+v", r.code, r)
	}
	if err := json.Unmarshal([]byte(r.out), &one); err != nil {
		t.Fatalf("one ID must print one object: %v\n%s", err, r.out)
	}
	if one.ID != "held-up" || one.Ready || len(one.Gaps) != 1 || one.Gaps[0].Gap != "blocked-by" || one.Gaps[0].ID != "stopper" || one.Gaps[0].Title != "Stopper" {
		t.Errorf("one: %+v", one)
	}
	var many []readyJSON
	r = p.pmo("check", "ready-one", "held-up", "--json")
	if err := json.Unmarshal([]byte(r.out), &many); err != nil || len(many) != 2 {
		t.Fatalf("several IDs must print an array: %v\n%s", err, r.out)
	}
	if !many[0].Ready || many[0].Gaps == nil || len(many[0].Gaps) != 0 || many[1].Ready {
		t.Errorf("many: %+v", many)
	}
	if !strings.Contains(r.out, `"gaps":[]`) {
		t.Errorf("a ready item has an empty gaps list: %s", r.out)
	}
	bad := p.pmo("check", "no-such-item", "--json")
	if bad.code != 1 || !strings.Contains(bad.err, `"code":"not-found"`) {
		t.Errorf("unknown ID under --json: %+v", bad)
	}
}

func TestReopenAsksForTheReason(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add feature "Was verified" --id was-verified --status verified --proof TestV
add feature "Was claimed" --id was-claimed --status claimed
add feature "Noted back" --id noted-back --status verified --proof TestV
add feature "Claimed noted" --id claimed-noted --status claimed
`, "batch")
	const ask = `say why it went back with pmo set `
	r := p.pmo("set", "was-verified", "status=building")
	if r.code != 0 || !strings.Contains(r.err, "reopened verified item") || !strings.Contains(r.err, ask+`was-verified note="<why>"`) || !strings.Contains(r.err, "re-verify") || strings.Count(r.err, "pmo: hint:") != 1 {
		t.Errorf("verified without note: %+v", r)
	}
	r = p.pmo("set", "was-claimed", "status=building")
	if r.code != 0 || !strings.Contains(r.err, "reopened claimed item") || !strings.Contains(r.err, ask+`was-claimed note="<why>"`) || strings.Count(r.err, "pmo: hint:") != 1 {
		t.Errorf("claimed without note: %+v", r)
	}
	r = p.pmo("set", "noted-back", "status=building", "note=test failed on edge case")
	if r.code != 0 || !strings.Contains(r.err, "re-verify") || strings.Contains(r.err, "say why") {
		t.Errorf("verified with note: %+v", r)
	}
	r = p.pmo("set", "claimed-noted", "status=specced", "note=spec was wrong")
	if r.code != 0 || !strings.Contains(r.err, "reopened claimed item") || strings.Contains(r.err, "say why") {
		t.Errorf("claimed with note: %+v", r)
	}
	// Going forward or beside the line asks for no reason.
	p.pmoOK("add", "feature", "Fwd", "--id", "fwd", "--status", "building")
	if r := p.pmo("set", "fwd", "status=claimed"); strings.Contains(r.err, "reopened") {
		t.Errorf("claiming is not reopening: %+v", r)
	}
	if r := p.pmo("set", "fwd", "status=verified", "proof=TestFwd"); strings.Contains(r.err, "reopened") {
		t.Errorf("verifying is not reopening: %+v", r)
	}
}

func TestVerifiedProofOnHoldAndAfterResuming(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	for _, tc := range []struct {
		id, next, newProof, wantProof string
		hold                          bool
	}{
		{id: "direct", next: "building"},
		{id: "resume", next: "building", hold: true},
		{id: "run-again", next: "building", newProof: "Second run", wantProof: "Second run", hold: true},
		{id: "return", next: "verified", wantProof: "First run", hold: true},
	} {
		p.add("feature", tc.id, "--id", tc.id, "--status", "verified", "--proof", "First run")
		if tc.hold {
			p.pmoOK("set", tc.id, "status=on-hold")
			if got := p.pmoOK("show", tc.id, "--json", "--select", "status,from,proof"); !strings.Contains(got, `"from":"verified"`) || !strings.Contains(got, `"proof":"First run"`) {
				t.Errorf("%s on hold: %s", tc.id, got)
			}
		}
		args := []string{"set", tc.id, "status=" + tc.next}
		if tc.newProof != "" {
			args = append(args, "proof="+tc.newProof)
		}
		r := p.pmo(args...)
		if r.code != 0 || strings.Contains(r.err, "reopened verified item") != (tc.next == "building") {
			t.Fatalf("%s: %+v", tc.id, r)
		}
		var shown map[string]string
		got := p.pmoOK("show", tc.id, "--json", "--select", "status,from,proof")
		if err := json.Unmarshal([]byte(got), &shown); err != nil {
			t.Fatal(err)
		}
		if shown["status"] != tc.next || shown["from"] != "" || shown["proof"] != tc.wantProof {
			t.Errorf("%s: %s", tc.id, got)
		}
	}
	if r := p.pmo("check", "resume"); r.code != 4 || !strings.Contains(r.out, "no proof yet") {
		t.Errorf("reopened work needs new proof: %+v", r)
	}
}

func TestReopenNoteReachesTheListOfNotesAndShow(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add feature "Sent back" --id sent-back --status claimed
`, "batch")
	p.pmoOK("set", "sent-back", "status=building", "note=missed the empty-store case")
	if got := p.pmoOK("show", "sent-back"); !strings.Contains(got, "missed the empty-store case") {
		t.Errorf("show lacks the note:\n%s", got)
	}
	if got, want := p.pmoOK("list", "--note", ":any", "--select", "note", "--titles"), "sent-back  Sent back  note=missed the empty-store case\n"; got != want {
		t.Errorf("the list of notes = %q, want %q", got, want)
	}
}
