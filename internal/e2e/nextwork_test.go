package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRoadStopsStayRequiredOutsideTheWorkQueue(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add milestone "Sign off" --id sign --status agreed
add checkpoint "Prepare" --id prepare --status agreed
add feature "Export" --id export --status agreed
add checkpoint "Other work" --id other --status on-hold
add release "Public build" --id public --status claimed
plan sign export --in prepare --first
link prepare delivers other
link public delivered-by prepare
`, "batch")
	p.commitAt(day(1))
	out := p.pmoOK("summary", "--no-ids")
	wantAll(t, out, "planning, 0 of 4 delivered items verified", "next: -  agreed  Export",
		"pending delivery: milestone  agreed  Sign off", "pending delivery: checkpoint  on-hold  Other work",
		"pending delivery: release  claimed  Public build")
	if strings.Contains(out, "  verify:") || strings.Contains(out, "  planned:") || strings.Contains(out, "[sign]") {
		t.Fatal(out)
	}
	checkPendingStops(t, p.pmoOK("summary", "--json"))
	wantLines(t, p.pmoOK("list", "--from", "prepare", "--follow", "owns", "--depth", "1", "--titles"), "export  Export")
	wantAll(t, p.pmoOK("show", "sign"), "delivered-by  prepare", "work: none")
	if p.git("status", "--porcelain") != "" {
		t.Fatal("a read changed the plan")
	}
	p.pmoOK("set", "export", "status=verified", "proof=roundtrip")
	remaining := p.pmoOK("summary")
	wantAll(t, remaining, "testing, 1 of 4 delivered items verified", "no next: 3 road stops still required")
	for _, args := range [][]string{{"check", "prepare"}, {"check", "prepare", "--delivery"}} {
		r := p.pmo(args...)
		if r.code != 4 {
			t.Fatal(r)
		}
		wantAll(t, r.out, "Sign off", "Other work", "Public build")
	}
	p.pmoInOK("set sign status=verified proof=review\nset other status=archived\nset public status=verified proof=published\n", "batch")
	wantAll(t, p.pmoOK("summary"), "3 of 3 delivered items verified", "no open direct work remains")
	wantAll(t, p.pmoOK("check", "prepare"), "prepare  ready")
}

func checkPendingStops(t *testing.T, text string) {
	t.Helper()
	var s struct {
		Scopes []struct {
			Checkpoint struct {
				Next            struct{ ID string }
				Planned, Verify []struct{ ID string }
				Pending         []struct{ ID, Kind, Status, Title string } `json:"pending_stops"`
			}
		}
	}
	if err := json.Unmarshal([]byte(text), &s); err != nil || len(s.Scopes) != 1 {
		t.Fatalf("%v %s", err, text)
	}
	c := s.Scopes[0].Checkpoint
	if c.Next.ID != "export" || len(c.Planned) != 1 || c.Planned[0].ID != "export" || len(c.Verify) != 0 {
		t.Fatal(text)
	}
	if len(c.Pending) != 3 || c.Pending[0].ID != "sign" || c.Pending[0].Kind != "milestone" ||
		c.Pending[0].Status != "agreed" || c.Pending[0].Title != "Sign off" {
		t.Fatal(text)
	}
}

func TestDeliveredStopDoesNotActivateItsCheckpoint(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add checkpoint "First" --id first --status agreed
add checkpoint "Later" --id later --status agreed
add milestone "Review" --id review --status building
plan review --in later --first
`, "batch")
	wantAll(t, p.pmoOK("summary"), "First [first] — planning")
	p.pmoOK("set", "first", "status=archived")
	wantAll(t, p.pmoOK("summary"), "Later [later] — planning", "no next: 1 road stop still required")
}

func TestNextWorkPreservesPlanAndSeparatesProof(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "Ship" --id ship --status agreed
add issue "Choose format" --id question --class discussion
add feature "Export" --id export --status agreed
add task "Send a report" --id send --status agreed
add bug "Parse quotes" --id fix --status claimed
add eval "Read quoted fields" --id quotes
add taskset "Review result" --id review --on bug
link fix must-pass quotes
link question blocks export
link export blocks send
plan export send fix --in ship --first
`, "batch")
	p.commitAt(day(1))
	first := p.pmoOK("summary", "--no-ids")
	wantAll(t, first, "planned: Export (blocked by Choose format) → Send a report (blocked by Export) → Parse quotes (claimed)",
		"verify: Parse quotes — needs Read quoted fields, Review result, proof", "Choose format — holds up 1 item")
	for _, bad := range []string{"  next: ", " [fix]", " [question]", " [review]", " [quotes]"} {
		if strings.Contains(first, bad) {
			t.Fatalf("found %q in %s", bad, first)
		}
	}
	checkNextReport(t, p.pmoOK("summary", "--json"))
	if p.git("status", "--porcelain") != "" {
		t.Fatal("summary changed the plan")
	}

	p.pmoOK("set", "question", "status=verified", "proof=chosen")
	now := p.pmoOK("summary")
	wantAll(t, now, "next: export  -  agreed  Export", "verify: fix  Parse quotes", "planned: export → send (blocked by export) → fix (claimed)")
	p.pmoOK("link", "send", "blocks", "fix")
	if out := p.pmoOK("summary"); strings.Contains(out, "  verify:") || !strings.Contains(out, "fix (blocked by send)") {
		t.Fatal(out)
	}
}

func checkNextReport(t *testing.T, text string) {
	t.Helper()
	var s struct {
		Scopes []struct {
			Checkpoint struct {
				Next    *struct{ ID string }
				Blocked int
				Planned []struct {
					ID      string
					Blocked []struct{ ID string } `json:"blocked_by"`
				}
				Verify []struct {
					ID    string
					Needs []struct{ Type, Source, ID string }
				}
			}
		}
	}
	if err := json.Unmarshal([]byte(text), &s); err != nil || len(s.Scopes) != 1 {
		t.Fatalf("%v %s", err, text)
	}
	c := s.Scopes[0].Checkpoint
	if c.Next != nil || c.Blocked != 2 || len(c.Planned) != 3 || len(c.Verify) != 1 || c.Verify[0].ID != "fix" {
		t.Fatal(text)
	}
	if c.Planned[0].ID != "export" || len(c.Planned[0].Blocked) != 1 || c.Planned[0].Blocked[0].ID != "question" || c.Planned[1].ID != "send" || c.Planned[2].ID != "fix" {
		t.Fatal(text)
	}
	g := c.Verify[0].Needs
	if len(g) != 3 || g[0].ID != "quotes" || g[1].ID != "review" || g[1].Source != "standing" || g[2].Type != "proof" {
		t.Fatal(text)
	}
}
