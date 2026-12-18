package e2e

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// docVersionLine is the last line of a doc that pmo wrote, which names the version that wrote it, with the empty
// line before it.
var docVersionLine = regexp.MustCompile(`\n<!-- pmo-doc: [^ ]+ -->\n$`)

// withoutDocVersion is a doc without its last line, which names the version of pmo that wrote it.
func withoutDocVersion(doc string) string {
	return docVersionLine.ReplaceAllString(doc, "")
}

func TestADocNamesTheVersionThatWroteItAndAnOlderPmoLeavesIt(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("design", "Keep it calm", "--id", "calm")
	doc := p.read("DESIGNS.md")
	if !docVersionLine.MatchString(doc) || !strings.HasSuffix(doc, "\n\n<!-- pmo-doc: "+pmoVersion(t, p)+" -->\n") {
		t.Fatalf("the doc does not end with the version that wrote it:\n%s", doc)
	}
	// a newer pmo wrote the docs: this one changes the store, writes no doc and says why
	newer := strings.Replace(doc, "<!-- pmo-doc: "+pmoVersion(t, p)+" -->", "<!-- pmo-doc: 99.0.0 -->", 1)
	p.write("DESIGNS.md", newer)
	r := p.pmo("set", "calm", "title=Keep it calm and quiet")
	if r.code != 0 || !strings.Contains(r.err, "left 1 doc as pmo 99.0.0 wrote them; this is pmo "+pmoVersion(t, p)) {
		t.Errorf("set: exit %d %q", r.code, r.err)
	}
	if p.read("DESIGNS.md") != newer {
		t.Errorf("an older pmo wrote over the doc of a newer one:\n%s", p.read("DESIGNS.md"))
	}
	// render leaves it too, prints no line that a hook would take for a doc to commit, and check does not call it stale
	if r := p.pmo("render"); r.code != 0 || strings.Contains(r.out, "DESIGNS.md") || !strings.Contains(r.err, "upgrade pmo") {
		t.Errorf("render: exit %d out %q err %q", r.code, r.out, r.err)
	}
	if r := p.pmo("render", "--check"); r.code != 0 || strings.Contains(r.out, "DESIGNS.md") {
		t.Errorf("render --check: exit %d out %q err %q", r.code, r.out, r.err)
	}
	// once the doc is in the hands of this version again, it is written, and stamped by this one
	p.write("DESIGNS.md", strings.Replace(newer, "<!-- pmo-doc: 99.0.0 -->", "<!-- pmo-doc: 0.0.1 -->", 1))
	p.pmoOK("render")
	if got := p.read("DESIGNS.md"); !strings.Contains(got, "Keep it calm and quiet") || !strings.HasSuffix(got, "<!-- pmo-doc: "+pmoVersion(t, p)+" -->\n") {
		t.Errorf("the doc was not written again:\n%s", got)
	}
}

func TestNewerDocSurvivesCRLFCheckout(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("design", "Original rule", "--id", "rule")
	doc := docVersionLine.ReplaceAllString(p.read("DESIGNS.md"), "\n<!-- pmo-doc: 99.0.0 -->\n")
	newer := strings.ReplaceAll(doc, "\n", "\r\n")
	p.write("DESIGNS.md", newer)
	p.pmoOK("set", "rule", "title=Updated rule")
	wantAll(t, p.pmoOK("show", "rule"), "Updated rule")
	wantAll(t, p.pmoOK("render", "--json"), "\"action\":\"left\"", "\"by\":\"99.0.0\"")
	if p.read("DESIGNS.md") != newer {
		t.Fatal("an older writer changed the document after checkout")
	}
}

func TestADocWhoseTextIsCurrentKeepsTheVersionThatWroteIt(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("design", "Keep it calm", "--id", "calm")
	older := strings.Replace(p.read("DESIGNS.md"), "<!-- pmo-doc: "+pmoVersion(t, p)+" -->", "<!-- pmo-doc: 0.0.1 -->", 1)
	p.write("DESIGNS.md", older)
	if out := p.pmoOK("render"); strings.Contains(out, "wrote") {
		t.Errorf("a release wrote a doc for its version alone:\n%s", out)
	}
	if p.read("DESIGNS.md") != older {
		t.Error("the doc changed")
	}
}

// pmoVersion is the release of the pmo under test, which it stamps on the docs it writes.
func pmoVersion(t *testing.T, p *project) string {
	t.Helper()
	var v struct {
		PMO string `json:"pmo"`
	}
	if err := json.Unmarshal([]byte(p.pmoOK("version", "--json")), &v); err != nil {
		t.Fatal(err)
	}
	release, _, _ := strings.Cut(v.PMO, "+") // a build between releases adds its commit, and stamps its docs as its release
	return release
}

// A doc that is written again only because this pmo writes it otherwise than an older one is named once, apart from
// the docs that the change itself writes, so that it can go in a commit of its own and not inside unrelated work.
func TestADocWrittenAgainForTheVersionAloneIsNamed(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("design", "Keep it calm", "--id", "calm")
	p.add("doc", "Guide", "--id", "guide", "--path", "GUIDE.md")
	v := pmoVersion(t, p)
	older := func(f, stamp string) { p.write(f, withoutDocVersion(p.read(f))+"\nas an older pmo wrote it\n"+stamp) }
	older("DESIGNS.md", "\n<!-- pmo-doc: 0.0.1 -->\n")
	older("GUIDE.md", "\n<!-- pmo-doc: 0.0.1 -->\n")
	if r := p.pmo("check"); !strings.Contains(r.err, "run `pmo render` alone and commit the docs on their own, apart from other work (2): DESIGNS.md, GUIDE.md") {
		t.Errorf("check does not say to write the docs alone first: %q", r.err)
	}
	r := p.pmo("set", "guide", "title=The guide")
	want := "pmo: note: this change also wrote 1 doc again that it does not touch, only because pmo 0.0.1 wrote it and this pmo " +
		v + " writes it otherwise; commit it on its own, apart from this change: DESIGNS.md\n"
	if r.code != 0 || !strings.HasPrefix(r.err, want) {
		t.Errorf("set: exit %d %q; want %q", r.code, r.err, want)
	}
	if r := p.pmo("set", "calm", "title=Keep it quiet"); strings.Contains(r.err, "pmo: note:") {
		t.Errorf("a doc this pmo wrote is named again: %q", r.err)
	}
	older("DESIGNS.md", "\n<!-- pmo-doc: 0.0.2 -->\n")
	r = p.pmo("render")
	if r.code != 0 || !strings.HasPrefix(r.out, "wrote  DESIGNS.md\nunchanged") || !strings.HasPrefix(r.err, "pmo: note: 1 doc was written again only because pmo 0.0.2 wrote it") {
		t.Errorf("render: exit %d out %q err %q", r.code, r.out, r.err)
	}
}
