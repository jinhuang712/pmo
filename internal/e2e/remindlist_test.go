package e2e

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// twelveUnproven makes twelve verified features with no proof, which one reminder names, cut after ten.
func twelveUnproven(p *project) {
	p.t.Helper()
	var lines strings.Builder
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(&lines, "add feature \"Feature %d\" --id f%d --status verified\n", i, i)
	}
	p.pmoInOK(lines.String(), "batch")
}

// A reminder on stderr names ten items and counts the rest, and says where the whole list is.
// check --reminders prints it whole, on stdout, and check --json stays as it was.
func TestACutReminderIsReadWhole(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	twelveUnproven(p)
	r := p.pmo("check")
	want := "pmo: reminder: verified with no proof (12): f1, f2, f3, f4, f5, f6, f7, f8, f9, f10 and 2 more; `pmo check --reminders` lists them all\n"
	if r.code != 0 || r.out != "" || noHints(r.err) != want {
		t.Errorf("check: exit %d %q\n%s\nwant:\n%s", r.code, r.out, r.err, want)
	}
	if r := p.pmo("check", "--json"); r.code != 0 || r.out != "[]\n" {
		t.Errorf("check --json holds the problems alone, as before: exit %d %q", r.code, r.out)
	}
	r = p.pmo("check", "--reminders")
	if r.code != 0 || strings.Contains(r.err, "pmo: reminder:") {
		t.Fatalf("check --reminders: exit %d\n%s", r.code, r.err)
	}
	wantAll(t, r.out, "verified with no proof (12)\n", "  f1  Feature 1\n", "  f11  Feature 11\n", "  f12  Feature 12\n")
	r = p.pmo("check", "--reminders", "--json")
	var got []struct {
		Text  string   `json:"text"`
		IDs   []string `json:"ids"`
		Files []string `json:"files"`
	}
	if err := json.Unmarshal([]byte(r.out), &got); err != nil || r.code != 0 {
		t.Fatalf("check --reminders --json: exit %d %v\n%s", r.code, err, r.out)
	}
	if len(got) != 1 || got[0].Text != "verified with no proof" || len(got[0].IDs) != 12 || got[0].IDs[11] != "f12" {
		t.Errorf("check --reminders --json = %+v", got)
	}
	if r := p.pmo("check", "--reminders", "f1"); r.code != 2 {
		t.Errorf("--reminders with an ID is a usage error: %+v", r)
	}
}

// A store with no reminder lists none, in text and in JSON, and a file that a reminder names is under files.
func TestReminderListOfFiles(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	if r := p.pmo("check", "--reminders"); r.code != 0 || r.out != "" {
		t.Errorf("no reminder: %+v", r)
	}
	if r := p.pmo("check", "--reminders", "--json"); r.code != 0 || r.out != "[]\n" {
		t.Errorf("no reminder in JSON: %+v", r)
	}
	p.pmoOK("add", "doc", "Notes", "--id", "notes", "--path", "NOTES.md")
	p.write("NOTES.md", p.read("NOTES.md")+"a line by hand\n")
	r := p.pmo("check", "--reminders", "--json")
	if !strings.Contains(r.out, `"files":["NOTES.md"]`) || strings.Contains(r.out, `"ids"`) {
		t.Errorf("a reminder of a file names it under files: %s", r.out)
	}
}

// check <id> says what check reminds of about the item, with the checkpoints that deliver it, and it takes nothing
// from its being ready.
func TestCheckOfAnItemShowsItsReminders(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "One" --id one
add checkpoint "Two" --id two
add feature "Shared" --id shared --status verified --proof TestShared
add feature "Alone" --id alone --status verified --proof TestAlone
link one delivers shared
link two delivers shared
`, "batch")
	r := p.pmo("check", "shared")
	want := "shared  ready\nshared  reminder  -  delivered by more than one checkpoint (one, two)\n"
	if r.code != 0 || r.out != want {
		t.Errorf("check shared: exit %d\n%s\nwant:\n%s", r.code, r.out, want)
	}
	r = p.pmo("check", "shared", "--json")
	var got struct {
		ID        string   `json:"id"`
		Ready     bool     `json:"ready"`
		Reminders []string `json:"reminders"`
	}
	if err := json.Unmarshal([]byte(r.out), &got); err != nil || r.code != 0 {
		t.Fatalf("check shared --json: exit %d %v\n%s", r.code, err, r.out)
	}
	if !got.Ready || len(got.Reminders) != 1 || got.Reminders[0] != "delivered by more than one checkpoint (one, two)" {
		t.Errorf("check shared --json = %+v", got)
	}
	if r := p.pmo("check", "alone", "--json"); r.code != 0 || strings.Contains(r.out, "reminders") {
		t.Errorf("an item with no reminder has no key for them: %+v", r)
	}
}
