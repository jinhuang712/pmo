package e2e

import (
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

// packedFixture is the fixture with its store upgraded to the packed form.
func packedFixture(t *testing.T) *fixture {
	t.Helper()
	skipIfPacked(t, "already exercises packed stores directly")
	fx := newFixture(t)
	fx.pmoOK("link", fx.c1, "delivers", fx.f11)
	fx.pmoInOK("A body.\n== a line that looks like an item\n", "set", fx.f2, "--body", "-")
	if fx.isPacked() {
		return fx
	}
	fx.pmoOK("upgrade")
	if !fx.isPacked() {
		t.Fatal("the upgrade did not pack the store")
	}
	return fx
}

func (p *project) isPacked() bool { return store.IsPacked([]byte(p.read(store.FileName))) }

// The text form taken out and put back gives the same file, byte for byte.
func TestTextOutAndBackIsTheSameFile(t *testing.T) {
	t.Parallel()
	fx := packedFixture(t)
	before := fx.storeText()
	text := fx.pmoOK("text")
	if !strings.HasPrefix(text, "pmo 2\n") || !strings.Contains(text, "\\== a line that looks like an item") {
		t.Fatalf("the text form:\n%s", text)
	}
	fx.write("store.txt", text)
	out := fx.pmoOK("replace", "store.txt")
	if out != "replaced the content of project.pmo with store.txt: 0 added, 0 changed, 0 removed; the settings are the same\n" {
		t.Errorf("replace said %q", out)
	}
	if fx.storeText() != before {
		t.Error("the same content put back changed the file")
	}
	if got := fx.pmoOK("text", "project.pmo"); got != text {
		t.Errorf("text of a named file:\n%s", got)
	}
}

// A repaired text put back changes the items that were repaired, and keeps the form.
func TestRepairedTextIsPutBack(t *testing.T) {
	t.Parallel()
	fx := packedFixture(t)
	text := fx.pmoOK("text")
	text = strings.Replace(text, "title: Keeping the context", "title: Keeping all the context", 1)
	text += "\n== later\nkind: feature\n\ntitle: Later\n\nstatus: idea\n\nrank: z\n"
	fx.write("store.txt", text)
	if out := fx.pmoOK("replace", "store.txt", "--json"); out != `{"file":"store.txt","added":1,"changed":1,"removed":0,"settings":false,"form":"packed"}`+"\n" {
		t.Errorf("replace --json said %q", out)
	}
	if !fx.isPacked() {
		t.Fatal("the store is no longer packed")
	}
	if got := fx.pmoOK("text"); !strings.Contains(got, "title: Keeping all the context\n") || !strings.Contains(got, "\n== later\n") {
		t.Errorf("after the replace:\n%s", got)
	}
	if out := fx.pmoOK("show", "later"); !strings.Contains(out, "title:    Later") {
		t.Errorf("show later: %s", out)
	}
}

// A text that does not read is refused with its line, and the store stays as it was.
func TestReplaceRefusesABrokenText(t *testing.T) {
	t.Parallel()
	fx := packedFixture(t)
	before := fx.storeText()
	fx.write("store.txt", "pmo 2\n\n== a\nkind feature\n")
	r := fx.pmo("replace", "store.txt")
	if r.code != 1 || !strings.Contains(r.err, "store.txt: line 3") {
		t.Errorf("replace of a broken text: %+v", r)
	}
	if fx.storeText() != before {
		t.Error("a refused replace changed the store")
	}
}

// A text of version 1 put into a packed store is upgraded on the way.
func TestReplaceLiftsAText(t *testing.T) {
	t.Parallel()
	fx := packedFixture(t)
	fx.write("store.txt", "pmo 1\n\n== ant\nkind: feature\n\ntitle: Ant\n\nstatus: idea\n\nrank: a\n\nstep: b\n\n"+
		"== road\nkind: checkpoint\n\ntitle: Road\n\nstatus: idea\n\nrank: b\n\nlink: delivers ant\n")
	fx.pmoOK("replace", "store.txt")
	want := "pmo 2\n\n== ant\nkind: feature\n\ntitle: Ant\n\nstatus: idea\n\nrank: a\n\n" +
		"== road\nkind: checkpoint\n\ntitle: Road\n\nstatus: idea\n\nrank: b\n\nlink: delivers ant step=b\n"
	if got := fx.pmoOK("text"); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A store in text form is printed as it is.
func TestTextOfATextStoreIsTheFile(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.textOnly("it is about a store in text form")
	p.add("feature", "One")
	if got := p.pmoOK("text"); got != p.storeText() {
		t.Errorf("text:\n%s", got)
	}
}
