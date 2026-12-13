package merge

import (
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

// seen is what a person can read after a merge: the result in text form, and the text of every side a conflict shows.
func seen(t *testing.T, b, o, th []byte) (string, []Conflict) {
	t.Helper()
	out, cs, err := Merge(b, o, th)
	if err != nil {
		t.Fatal(err)
	}
	m, err := store.Parse(out)
	if err != nil {
		t.Fatalf("result does not parse: %v", err)
	}
	all := string(m.Bytes())
	for _, c := range cs {
		all += "\n" + c.Base + "\n" + c.Ours + "\n" + c.Theirs
	}
	return all, cs
}

// mustKeep merges in both directions, in text and packed form, several times, and fails unless every run reports a
// conflict on the ID and every contribution can still be read.
func mustKeep(t *testing.T, b, one, other string, contributions ...string) {
	t.Helper()
	forms := map[string]func(string) []byte{
		"text":   func(s string) []byte { return []byte(s) },
		"packed": func(s string) []byte { return packedOf(t, s) },
	}
	for name, form := range forms {
		for _, dir := range []struct{ o, th string }{{one, other}, {other, one}} {
			first := ""
			for range 6 {
				all, cs := seen(t, form(b), form(dir.o), form(dir.th))
				if !hasIDConflict(cs) {
					t.Fatalf("%s: no conflict on the ID: %v", name, cs)
				}
				for _, want := range contributions {
					if !strings.Contains(all, want) {
						t.Fatalf("%s: %q is lost:\n%s", name, want, all)
					}
				}
				if first == "" {
					first = all
				} else if all != first {
					t.Fatalf("%s: the result changes from run to run", name)
				}
			}
		}
	}
}

func hasIDConflict(cs []Conflict) bool {
	for _, c := range cs {
		if c.Field == "id" {
			return true
		}
	}
	return false
}

// One side renames an item to an ID that the other side gives to a new item of its own.
func TestRenameOntoAnIDTheOtherSideAddedKeepsBoth(t *testing.T) {
	b := file(base("a0000"))
	renamed := file(renamedItem("another"))
	added := file(base("a0000"), item("another", []string{"kind: feature", "title: Their another", "status: idea", "rank: b"}, "their body"))
	mustKeep(t, b, renamed, added, "T a0000", "Their another", "their body")
}

// Both sides rename a different item to the same new ID.
func TestTwoItemsRenamedToOneIDKeepsBoth(t *testing.T) {
	b := file(base("a0000"), base("b0000"))
	o := file(renamedItem("same"), base("b0000"))
	th := file(base("a0000"), item("same", []string{"kind: feature", "title: T b0000", "status: idea", "rank: a", "was: b0000"}, ""))
	mustKeep(t, b, o, th, "T a0000", "T b0000")
}

// A rename whose target is free on the other side is still followed.
func TestRenameBesideAnUnrelatedAddIsClean(t *testing.T) {
	b := file(base("a0000"))
	o := file(renamedItem("another"))
	th := file(base("a0000"), base("b0000"))
	got, cs := run(t, b, o, th)
	wantClean(t, got, cs, file(renamedItem("another"), base("b0000")))
}
