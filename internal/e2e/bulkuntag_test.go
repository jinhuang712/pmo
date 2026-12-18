package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBulkUntag(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoOK("add", "feature", "One", "--id", "one", "--tag", "cp1,keep,old")
	p.pmoOK("add", "feature", "Two", "--id", "two", "--tag", "cp1,cp2,stay")
	p.pmoOK("add", "feature", "Three", "--id", "three", "--tag", "stay")

	if out := p.pmoOK("untag", "one", "--all"); out != "one  -\n" {
		t.Fatalf("untag --all: %q", out)
	}
	if out := p.pmoOK("untag", "--everywhere", "cp1", "cp2"); out != "two  stay\n" {
		t.Fatalf("untag --everywhere: %q", out)
	}
	if got := p.pmoOK("untag", "--everywhere", "absent", "--json"); got != `{"items":[]}`+"\n" {
		t.Fatalf("absent --everywhere json: %q", got)
	}
	// Bare untag with one arg still exits 2; conflicting/invalid flag combinations fail usage.
	for _, args := range [][]string{{"untag", "two"}, {"untag", "two", "--all", "stay"}, {"untag", "--all", "--everywhere", "stay"}, {"untag", "--everywhere"}} {
		if r := p.pmo(args...); r.code != 2 {
			t.Errorf("%v: exit %d %q, want 2", args, r.code, r.err)
		}
	}
	p.pmoOK("tag", "one", "old", "batch-tag")
	jsonOut := p.pmoInOK2("untag --everywhere batch-tag\nuntag two --all\n", "batch", "--json")
	var got []string
	if err := json.Unmarshal([]byte(jsonOut), &got); err != nil || len(got) != 2 || got[0] != "one  old" || got[1] != "two  -" {
		t.Errorf("batch untag json = %q err=%v", jsonOut, err)
	}
	if strings.Contains(p.pmoOK("list"), "batch-tag") {
		t.Error("batch-tag was not removed")
	}
	// Flag-after-ID and flag-before-ID forms both work; help documents settable fields and forms.
	p.pmoOK("tag", "three", "x1", "x2")
	if out := p.pmoOK("untag", "--all", "three"); out != "three  -\n" {
		t.Errorf("untag --all before id: %q", out)
	}
	p.pmoOK("tag", "three", "x1")
	if out := p.pmoOK("untag", "x1", "--everywhere"); out != "three  -\n" {
		t.Errorf("untag --everywhere after tag: %q", out)
	}
	wantAll(t, p.pmoOK("help", "set"), "Fields: title, summary, status, proof, note", "scope=a,b", "on=feature,checkpoint", "clears an optional field")
	wantAll(t, p.pmoOK("help", "untag"), "pmo untag <id> --all", "pmo untag --everywhere <tag>...", "before or after positional arguments")
	wantAll(t, p.pmoOK("help", "tag"), "pmo tag --rename <old> <new>", "pmo tag --into <new> <old>...")
}

func TestBulkTagJSONUsesLowercaseItemKeys(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK("add feature One --id one --tag old,keep\nadd feature Two --id two --tag old\n", "batch")
	// JSON decoding into a Go struct would also accept the old uppercase names.
	const want = `{"items":[{"id":"one","tags":["keep"]},{"id":"two","tags":[]}]}` + "\n"
	for _, args := range [][]string{
		{"untag", "--everywhere", "old", "--json", "--dry-run"},
		{"untag", "--everywhere", "old", "--json", "--select", "items"},
	} {
		if got := p.pmoOK(args...); got != want {
			t.Errorf("%v returned %q, want %q", args, got, want)
		}
	}
	for _, args := range [][]string{
		{"tag", "--rename", "keep", "done"},
		{"tag", "--into", "done", "keep"},
	} {
		got := p.pmoOK(append(args, "--json", "--dry-run", "--select", "items")...)
		if got != `{"items":[{"id":"one","tags":["done"]}]}`+"\n" {
			t.Errorf("%v returned %q", args, got)
		}
	}
}
