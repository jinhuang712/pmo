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
		"pmo: skeleton; read a part whole with `pmo show feat-a --select <part> --whole` (proof, children, links, context, body) or `pmo show feat-a` for all",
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
	if !strings.Contains(plain, "Beta note") || !strings.Contains(plain, "without `--bone`, adding `--select <part> --whole`") {
		t.Errorf("bone --no-ids missing title or safe footer:\n%s", plain)
	}
}

func TestShowBoneContextUnboundedAndNoIDsHidesWasAndModule(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("add module Core --id secret-mod --path core\n")
	b.WriteString("add feature \"Main work\" --id old-name --in secret-mod\n")
	b.WriteString("rename old-name new-name\n")
	for i := range 8 {
		b.WriteString("add eval \"Eval " + string(rune('A'+i)) + "\" --id ev-" + string(rune('a'+i)) + "\n")
		b.WriteString("link new-name must-pass ev-" + string(rune('a'+i)) + "\n")
	}
	p := newQueryProject(t, b.String())

	// Skeleton context bytes must match full unbounded context, not the 5-entry capped view.
	boneRaw := p.pmoOK("show", "new-name", "--bone", "--json")
	var bone struct {
		Context bonePart `json:"context"`
	}
	if err := json.Unmarshal([]byte(boneRaw), &bone); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	fullCtx := p.pmoOK("show", "new-name", "--whole", "--select", "context")
	_, ctxBody, _ := strings.Cut(fullCtx, "context:\n")
	if bone.Context.Bytes != len(ctxBody) {
		t.Errorf("skeleton context bytes=%d, want unbounded context bytes=%d", bone.Context.Bytes, len(ctxBody))
	}

	// --no-ids hides former IDs and resolves selected module ID to its title in both show and show --bone.
	for _, args := range [][]string{
		{"show", "new-name", "--no-ids", "--select", "title,was,module"},
		{"show", "new-name", "--bone", "--no-ids", "--select", "title,was,module"},
	} {
		out := p.pmoOK(args...)
		if strings.Contains(out, "old-name") || strings.Contains(out, "secret-mod") {
			t.Errorf("%v leaked IDs:\n%s", args, out)
		}
		if !strings.Contains(out, "module:   Core") {
			t.Errorf("%v did not resolve module title:\n%s", args, out)
		}
	}

	// Flags generated after -- stay before --.
	dashOut := p.pmoOK("show", "--bone", "--", "new-name")
	if !strings.Contains(dashOut, "`pmo show --select <part> --whole -- new-name`") {
		t.Errorf("-- terminator placement:\n%s", dashOut)
	}
}

func TestPaginatedBoneCutFooterDropsBoneFromWhole(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	ids := make([]string, 0, 25)
	for i := range 25 {
		id := "bone-item-" + string(rune('a'+i))
		ids = append(ids, id)
		b.WriteString("add feature \"Item with long title " + strings.Repeat("word ", 12) + "\" --id " + id + " --body \"Body text.\"\n")
	}
	p := newQueryProject(t, b.String())
	args := append([]string{"show", "--bone"}, ids...)
	out := p.pmoOK(args...)
	if !strings.Contains(out, "--bone") || strings.Contains(out, "--bone --whole") {
		t.Errorf("paginated bone cut footer suggested invalid --bone --whole:\n%s", out[max(0, len(out)-350):])
	}
	if !strings.Contains(out, "--page 2` prints the next 8 KB, and `pmo show ") || !strings.Contains(out, "--whole` all of it") {
		t.Errorf("paginated bone cut footer missing recovery commands:\n%s", out[max(0, len(out)-350):])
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
