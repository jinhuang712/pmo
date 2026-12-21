package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestShowBoneTextAndSelect(t *testing.T) {
	t.Parallel()
	p := newQueryProject(t, `add checkpoint "First stop" --id c1
add feature "Build the skeleton" --id feat-a --status verified --proof "TestOne; TestTwo; `+strings.Repeat("detail ", 25)+`"
add task "Sub task" --id task-a --in feat-a
add issue "Related issue" --id issue-a
plan feat-a --in c1
link feat-a relates issue-a`)
	body := "First paragraph of the body that summarizes the item.\n\nSecond paragraph with more details.\nThird line."
	if r := p.invoke(body, "set", "feat-a", "--body", "-"); r.code != 0 {
		t.Fatalf("set body: %+v", r)
	}

	out := p.pmoOK("show", "feat-a", "--bone")
	for _, want := range []string{
		"feat-a",
		"title:    Build the skeleton",
		"proof:    ",
		"children: 1 item (",
		"links:    2 items (",
		"context:  ",
		"work: c1",
		"body:     4 lines (",
		"First paragraph of the body",
		"pmo: skeleton; read a part whole with `pmo show feat-a --select <part>` (proof, children, links, context, body) or `pmo show feat-a` for all",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("bone output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Second paragraph with more details") {
		t.Errorf("bone output leaked full body:\n%s", out)
	}

	// Reading a single part with --select returns it whole.
	wholeBody := p.pmoOK("show", "feat-a", "--select", "body")
	if !strings.Contains(wholeBody, "Second paragraph with more details") {
		t.Errorf("--select body did not return whole body:\n%s", wholeBody)
	}

	// --bone composes with --select and lists only selected skeleton parts.
	onlyBody := p.pmoOK("show", "feat-a", "--bone", "--select", "title,body")
	if !strings.Contains(onlyBody, "body:     4 lines (") || !strings.Contains(onlyBody, "(body)") || strings.Contains(onlyBody, "links:") {
		t.Errorf("bone + select:\n%s", onlyBody)
	}

	// --bone with --whole is refused.
	if r := p.invoke("", "show", "feat-a", "--bone", "--whole"); r.code != 2 || !strings.Contains(r.err, "give only one of --bone and --whole") {
		t.Errorf("bone + whole: %+v", r)
	}
}

func TestShowBoneJSONAndNoIDs(t *testing.T) {
	t.Parallel()
	p := newQueryProject(t, `add feature "Alpha item" --id alpha-secret
add issue "Beta note" --id beta-secret
link alpha-secret relates beta-secret`)
	if r := p.invoke("References [[beta-secret]] here.\nLine two.", "set", "alpha-secret", "--body", "-"); r.code != 0 {
		t.Fatalf("set body: %+v", r)
	}

	raw := p.pmoOK("show", "alpha-secret", "--bone", "--json")
	var got struct {
		ID    string    `json:"id"`
		Links *bonePart `json:"links"`
		Body  *bonePart `json:"body"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("unmarshal bone json: %v\n%s", err, raw)
	}
	if got.ID != "alpha-secret" || got.Links == nil || got.Links.Count != 1 || got.Body == nil || got.Body.Lines != 2 {
		t.Errorf("unexpected bone json: %+v", got)
	}

	selected := p.pmoOK("show", "alpha-secret", "--bone", "--json", "--select", "title,body")
	if !strings.Contains(selected, `"body":{"bytes":`) || strings.Contains(selected, `"links":`) {
		t.Errorf("bone json select: %s", selected)
	}

	plain := p.pmoOK("show", "alpha-secret", "--bone", "--no-ids")
	if strings.Contains(plain, "alpha-secret") || strings.Contains(plain, "beta-secret") {
		t.Errorf("bone --no-ids leaked ID:\n%s", plain)
	}
	if !strings.Contains(plain, "Beta note") || !strings.Contains(plain, "repeat the same read") {
		t.Errorf("bone --no-ids missing title or safe footer:\n%s", plain)
	}
}

func TestPreviewLineAndContextFallback(t *testing.T) {
	t.Parallel()
	short := "short line"
	if got := previewLine(short); got != short {
		t.Errorf("short = %q", got)
	}
	long := strings.Repeat("word ", 30)
	got := previewLine(long)
	if !strings.HasSuffix(got, "…") || len([]rune(got)) > boneLineRunes+1 {
		t.Errorf("long preview = %q (runes %d)", got, len([]rune(got)))
	}
	if line := firstContextLine("  work: none\n  decisions: none\n  rules:\n    r1  rule\n"); line != "rules: r1  rule" {
		t.Errorf("firstContextLine = %q", line)
	}
	if line := firstContextLine("  work: none\n  decisions: none\n"); line != "work: none" {
		t.Errorf("all-none firstContextLine = %q", line)
	}
}
