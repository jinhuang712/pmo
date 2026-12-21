package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInlineBodyOnAddAndSet(t *testing.T) {
	t.Parallel()
	p := newQueryProject(t, `add issue "Ref target" --id target-item`)

	p.pmoOK("add", "task", "Inline add", "--id", "inline-task", "--body", "First sentence referencing [[target-item]].")
	out := p.pmoOK("show", "inline-task", "--select", "body")
	if !strings.Contains(out, "First sentence referencing [[target-item]].") {
		t.Fatalf("inline add body:\n%s", out)
	}

	// Inline --body on set replaces the body, even when the text is a field name.
	p.pmoOK("set", "inline-task", "--body", "status")
	out = p.pmoOK("show", "inline-task", "--select", "body")
	if !strings.Contains(out, "\nstatus\n") || strings.Contains(out, "First sentence") {
		t.Fatalf("inline set body:\n%s", out)
	}

	// Empty inline --body clears the body.
	p.pmoOK("set", "inline-task", "--body", "")
	if out := p.pmoOK("show", "inline-task", "--select", "body"); strings.Contains(out, "status") {
		t.Fatalf("clearing body failed:\n%s", out)
	}

	// Inline --body works inside a non-JSONL batch.
	if r := p.invoke("add task \"From batch\" --id batch-task --body \"Batch body text.\"\n", "batch"); r.code != 0 {
		t.Fatalf("batch inline body: %+v", r)
	}
	if out := p.pmoOK("show", "batch-task", "--select", "body"); !strings.Contains(out, "Batch body text.") {
		t.Fatalf("batch inline body missing:\n%s", out)
	}
}

func TestSetAppendBody(t *testing.T) {
	t.Parallel()
	p := newQueryProject(t, `add issue "Alpha" --id alpha
add issue "Beta" --id beta`)

	// Appending to an empty body sets it without leading blank lines.
	p.pmoOK("set", "alpha", "--append", "First entry.")
	if out := p.pmoOK("show", "alpha", "--select", "body"); !strings.HasSuffix(out, "\n\nFirst entry.\n") {
		t.Fatalf("append to empty:\n%q", out)
	}

	// Appending to a non-empty body separates with a blank line and resolves [[id]] refs.
	p.pmoOK("set", "alpha", "--append", "Second entry sees [[beta]].")
	if out := p.pmoOK("show", "alpha", "--select", "body"); !strings.HasSuffix(out, "\n\nFirst entry.\n\nSecond entry sees [[beta]].\n") {
		t.Fatalf("append to non-empty:\n%q", out)
	}

	// Appending via stdin and via @file both work.
	if r := p.invoke("Third from stdin.\n", "set", "alpha", "--append", "-"); r.code != 0 {
		t.Fatalf("append stdin: %+v", r)
	}
	noteFile := filepath.Join(p.dir, "more.md")
	if err := os.WriteFile(noteFile, []byte("Fourth from file.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.pmoOK("set", "alpha", "--append", "@more.md")
	out := p.pmoOK("show", "alpha", "--select", "body")
	want := "First entry.\n\nSecond entry sees [[beta]].\n\nThird from stdin.\n\nFourth from file.\n"
	if !strings.HasSuffix(out, want) {
		t.Fatalf("after stdin & file append:\n%q", out)
	}

	// Appending empty text leaves body unchanged.
	p.pmoOK("set", "alpha", "--append", "")
	if got := p.pmoOK("show", "alpha", "--select", "body"); got != out {
		t.Fatalf("empty append changed body:\n%q", got)
	}

	// --body and --append together are refused.
	if r := p.invoke("", "set", "alpha", "--body", "a", "--append", "b"); r.code != 2 || !strings.Contains(r.err, "give only one of --body and --append") {
		t.Errorf("both --body and --append: %+v", r)
	}

	// batch --jsonl can pass an appended body via the JSON body field with --append -.
	jsonl := `{"cmd":"set","args":["alpha","--append","-"],"body":"Fifth via jsonl."}` + "\n"
	if r := p.invoke(jsonl, "batch", "--jsonl"); r.code != 0 {
		t.Fatalf("jsonl append: %+v", r)
	}
	if got := p.pmoOK("show", "alpha", "--select", "body"); !strings.Contains(got, "Fifth via jsonl.") {
		t.Fatalf("jsonl append missing:\n%s", got)
	}
}

func TestBodyFlagsRejectOptionValuesWithoutEquals(t *testing.T) {
	t.Parallel()
	p := newQueryProject(t, `add feature "Alpha" --id alpha --body "Keep me."`)
	for _, args := range [][]string{
		{"set", "alpha", "--body", "--dry-run"},
		{"set", "alpha", "--append", "--dry-run"},
		{"add", "task", "New", "--body", "--dry-run"},
	} {
		if r := p.invoke("", args...); r.code != 2 || !strings.Contains(r.err, "needs a value") {
			t.Errorf("%v: exit %d err=%q", args, r.code, r.err)
		}
	}
	if got := p.pmoOK("show", "alpha", "--select", "body"); !strings.Contains(got, "Keep me.") || strings.Contains(got, "--dry-run") {
		t.Fatalf("rejected body write changed store:\n%s", got)
	}
	// Explicit --body=--dry-run passes literal text safely.
	p.pmoOK("set", "alpha", "--body=--dry-run")
	if got := p.pmoOK("show", "alpha", "--select", "body"); !strings.Contains(got, "\n--dry-run\n") {
		t.Fatalf("literal --body=--dry-run:\n%s", got)
	}
}

func TestLeadingBodyFlagPreservesFieldNamedItemID(t *testing.T) {
	t.Parallel()
	p := newQueryProject(t, `add feature "Proof item" --id proof`)
	p.pmoOK("set", "--append", "Review note", "proof", "status", "agreed")
	out := p.pmoOK("show", "proof", "--select", "status,body")
	if !strings.Contains(out, "agreed") || !strings.Contains(out, "Review note") {
		t.Fatalf("leading --append on field-named ID:\n%s", out)
	}
}

func TestSetAppendPreservesExistingReferencesAndFences(t *testing.T) {
	t.Parallel()
	p := newQueryProject(t, `add issue "Beta" --id beta
add issue "Beta gamma" --id beta-gamma
add issue "Doc" --id doc --body "Old ref [[beta]]."`)
	p.pmoOK("rm", "beta", "--force")
	// Appending unrelated prose must leave the existing broken [[beta]] byte-for-byte intact.
	p.pmoOK("set", "doc", "--append", "Appended prose seeing [[beta-gamma]].")
	out := p.pmoOK("show", "doc", "--select", "body")
	if !strings.Contains(out, "Old ref [[beta]].\n\nAppended prose seeing [[beta-gamma]].") {
		t.Fatalf("existing ref was rewritten:\n%s", out)
	}
	// Deferred batch refs also keep the existing prefix untouched.
	batch := "set doc --append \"Batch sees [[future]].\"\nadd issue \"Future\" --id future\n"
	if r := p.invoke(batch, "batch"); r.code != 0 {
		t.Fatalf("batch append with deferred ref: %+v", r)
	}
	out = p.pmoOK("show", "doc", "--select", "body")
	if !strings.Contains(out, "Old ref [[beta]].") || !strings.Contains(out, "Batch sees [[future]].") {
		t.Fatalf("batch append corrupted prefix:\n%s", out)
	}
	// An unclosed fenced block in existing body prevents resolving [[missing]] inside it.
	p.pmoOK("add", "issue", "Fenced", "--id", "fenced", "--body", "```txt\nopen fence")
	p.pmoOK("set", "fenced", "--append", "still code [[missing]]\n```")
	if got := p.pmoOK("show", "fenced", "--select", "body"); !strings.Contains(got, "still code [[missing]]") {
		t.Fatalf("fenced append:\n%s", got)
	}
}

func TestInlineAndJSONLBodyEnforceTextLimitAndCleanConflict(t *testing.T) {
	t.Parallel()
	p := newQueryProject(t, `add issue "Alpha" --id alpha`)
	over := strings.Repeat("a", 16<<20+1)
	if r := p.invoke("", "set", "alpha", "--body", over); r.code != 2 || !strings.Contains(r.err, "16 MiB") {
		t.Errorf("inline --body over limit: exit %d err=%q", r.code, r.err)
	}
	if r := p.invoke("set alpha --append "+over+"\n", "batch"); r.code != 2 || !strings.Contains(r.err, "16 MiB") {
		t.Errorf("batch inline --append over limit: exit %d err=%q", r.code, r.err)
	}
	jsonlOver := `{"cmd":"set","args":["alpha","--append","-"],"body":"` + over + `"}` + "\n"
	if r := p.invoke(jsonlOver, "batch", "--jsonl"); r.code != 2 || !strings.Contains(r.err, "16 MiB") {
		t.Errorf("jsonl body over limit: exit %d err=%q", r.code, r.err)
	}
	// Conflict between --append inline text and JSON body does not echo multiline body contents.
	jsonlConflict := `{"cmd":"set","args":["alpha","--append","line1\nline2"],"body":"json text"}` + "\n"
	if r := p.invoke(jsonlConflict, "batch", "--jsonl"); r.code != 2 || strings.Contains(r.err, "line2") {
		t.Errorf("jsonl conflict echoed body: exit %d err=%q", r.code, r.err)
	}
}
