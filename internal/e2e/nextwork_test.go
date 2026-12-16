package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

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
