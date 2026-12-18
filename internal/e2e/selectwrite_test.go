package e2e

import (
	"maps"
	"slices"
	"testing"
)

// withoutJSON gives a command without its own --json and --select, so that a test can add its own.
func withoutJSON(cmd []string) []string {
	var out []string
	for i := 0; i < len(cmd); i++ {
		switch cmd[i] {
		case "--json":
		case "--select":
			i++
		default:
			out = append(out, cmd[i])
		}
	}
	return out
}

// A write whose --select names no key of its result fails before it writes: the store and every file stay as they
// were, so a caller who corrects the key and tries again makes the change once.
func TestAMisspeltSelectOfAWriteLeavesEverythingAsItWas(t *testing.T) {
	t.Parallel()
	p := dryProject(t)
	for _, cmd := range dryCommands {
		cmd = withoutJSON(cmd)
		before := p.disk()
		r := p.pmo(append(slices.Clone(cmd), "--json", "--select", "misspelled")...)
		if r.code != 2 {
			t.Fatalf("%v: exit %d, want 2\n%s%s", cmd, r.code, r.out, r.err)
		}
		if changed := p.changedSince(before); len(changed) > 0 {
			t.Fatalf("%v: a refused --select changed %v", cmd, changed)
		}
		p.pmoOK(cmd...)
	}
}

// The links in bodies that a write keeps and breaks are keys of its result, even when this write kept and broke none.
func TestASelectOfAWriteMayNameTheLinkKeys(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	if got := p.pmoOK("add", "feature", "Plain", "--json", "--select", "id,kept_links,broken_links"); got != `{"id":"plain"}`+"\n" {
		t.Fatalf("got %q", got)
	}
}

func TestSelectWithoutResultFieldsFailsBeforeWriting(t *testing.T) {
	t.Parallel()
	p := &project{t: t, dir: t.TempDir()}
	p.git("init", "-q", "--template=")
	before := p.disk()
	wantFailure(t, p.pmo("init", "--json", "--select", "typo"), 2, "usage")
	if !maps.Equal(before, p.disk()) {
		t.Fatal("invalid selection initialized the repository")
	}

	p = newProject(t)
	before = p.disk()
	const add = "add task Test --id test\n"
	for _, args := range [][]string{{"batch"}, {"batch", "--dry-run"}, {"text"}} {
		wantFailure(t, p.pmoIn(add, append(args, "--json", "--select", "id")...), 2, "usage")
	}
	if !maps.Equal(before, p.disk()) {
		t.Fatal("invalid selection changed the project")
	}
	p.pmoInOK(add, "batch", "--json")
	p.pmoOK("show", "test")
}
