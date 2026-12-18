package e2e

import (
	"strings"
	"testing"
)

func TestHiddenTaskContext(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add feature "Send tickets" --id job-ticket
add task "Check entrance" --id review-foot --in job-ticket
add feature "Draw lobby plan" --id job-guide
add task "Check entrance" --id review-sign --in job-guide
add bug "Check entrance" --id review-code
add task "Confirm date" --id date-check
`, "batch")
	for _, flags := range [][]string{
		nil,
		{"--by", "status"},
		{"--titles"},
		{"--by", "status,priority"},
	} {
		out := p.pmoOK(append([]string{"--no-ids", "list"}, flags...)...)
		for _, want := range []string{
			"task  Send tickets › Check entrance",
			"task  Draw lobby plan › Check entrance",
			"bug  Check entrance",
			"Confirm date",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("%v: missing %q in %q", flags, want, out)
			}
		}
		for _, unwanted := range []string{"review-foot", "review-sign", "review-code", "Confirm date ("} {
			if strings.Contains(out, unwanted) {
				t.Errorf("%v: found %q in %q", flags, unwanted, out)
			}
		}
	}
	if got := p.pmoOK("--no-ids", "list", "task", "--titles", "--select", "title"); strings.Count(got, "title=Check entrance\n") != 2 {
		t.Errorf("selected values: %q", got)
	}
	if got := p.pmoOK("list", "task", "--titles"); strings.Contains(got, "›") {
		t.Errorf("list with IDs: %q", got)
	}
	if got := p.pmoOK("list", "task", "--json"); strings.Contains(got, "›") {
		t.Errorf("JSON list: %q", got)
	}
}

func TestHiddenSingleTitle(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoOK("add", "task", "Confirm date", "--id", "date-check")
	if got := p.pmoOK("--no-ids", "list", "task", "--titles"); got != "Confirm date\n" {
		t.Fatal(got)
	}
}

func TestHiddenTaskContextAmbiguous(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoOK("add", "task", "Confirm date", "--id", "date-first")
	p.pmoOK("add", "task", "Confirm date", "--id", "date-second")
	want := "Confirm date (ambiguous)\nConfirm date (ambiguous)\n"
	if got := p.pmoOK("--no-ids", "list", "task", "--titles"); got != want {
		t.Errorf("ambiguous names: %q, want %q", got, want)
	}
	if got := p.pmoOK("--no-ids", "list", "task", "--titles", "--limit", "1"); got != "Confirm date\n" {
		t.Errorf("only one returned row: %q", got)
	}
}

func TestHiddenTaskContextBeyondParent(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`add module "Main Hall" --id main --path main
add module "Back Hall" --id back --path back
add feature "Entrance" --id main-door --in main
add feature "Entrance" --id back-door --in back
add task "Check entrance" --id main-entrance --in main-door
add task "Check entrance" --id back-entrance --in back-door
add task "Check entrance" --id staff-entrance --in back-door --summary "Staff access"
`, "batch")
	want := "Main Hall › Check entrance\n" +
		"Back Hall › Check entrance (ambiguous)\n" +
		"Back Hall › Check entrance (ambiguous)\n"
	if got := p.pmoOK("--no-ids", "list", "task", "--titles"); got != want {
		t.Errorf("list order or context: %q, want %q", got, want)
	}
}

func TestHiddenNumberGroups(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add feature "Tickets" --id ticket-job
add task "Check" --in ticket-job --id ticket-gate
add feature "Guide" --id guide-job
add task "Check" --in guide-job --id guide-gate
add bug "Scan" --id scan-bug
`, "batch")
	for _, by := range []string{"number", "number,status", "status,number", "id"} {
		for _, extra := range [][]string{nil, {"--count"}} {
			out := p.pmoOK(append([]string{"--no-ids", "list", "--by", by}, extra...)...)
			wantAll(t, out, "Tickets › Check", "Guide › Check", "Scan")
			for _, leak := range []string{"1.1", "2.1", "ticket-gate", "guide-gate", "scan-bug"} {
				if strings.Contains(out, leak) {
					t.Errorf("%s exposed %q in %q", by, leak, out)
				}
			}
		}
	}
	// The feature and bug share a number. They must still form one group.
	out := p.pmoOK("--no-ids", "list", "--by", "number", "--count")
	wantAll(t, out, "number: Tickets, Scan (2)")
	wantAll(t, p.pmoOK("list", "--by", "number", "--count"), "number: 1 (2)", "number: 2.1 (1)")
}
