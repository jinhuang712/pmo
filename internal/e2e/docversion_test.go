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
