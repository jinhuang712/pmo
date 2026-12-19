package skillsync

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTheVersionStandsInATrailingCommentAndTheFrontmatterIsUntouched(t *testing.T) {
	src := []byte("---\nname: alpha\n---\n\nAlpha.\n")
	got := string(render(src, "pmo-alpha", "1.2.3"))
	if !strings.HasSuffix(got, "\n<!-- pmo-skill: 1.2.3 -->\n") {
		t.Errorf("no trailing version comment:\n%s", got)
	}
	if !strings.HasPrefix(got, "---\nname: pmo-alpha\n---\n\nAlpha.\n") {
		t.Errorf("the name in the frontmatter is not the folder:\n%s", got)
	}
	if v, ok := writtenBy([]byte(got)); !ok || v != "1.2.3" {
		t.Errorf("writtenBy = %q, %v", v, ok)
	}
	if _, ok := writtenBy(src); ok {
		t.Error("an unmarked file counts as written by pmo")
	}
	if _, ok := writtenBy([]byte("text\n<!-- pmo-skill: 1.0 -->\nmore\n")); ok {
		t.Error("a comment that is not the last line counts")
	}
}

func TestAFolderIsCurrentStaleMissingIncompleteOrBlocked(t *testing.T) {
	e := machine(t, "codex")
	codex := func() Status { return stateOf(t, e, "codex") }
	alpha := filepath.Join(codex().Dir, "pmo-alpha", "SKILL.md")
	beta := filepath.Join(codex().Dir, "pmo-beta", "SKILL.md")
	if s := codex(); s.State != StateMissing || s.Text() != "missing" {
		t.Fatalf("empty: %+v", s)
	}
	put(t, alpha, string(render([]byte("---\nname: alpha\n---\n\nAlpha.\n"), "pmo-alpha", "1.2.3")))
	if s := codex(); s.State != StateIncomplete || s.Text() != "incomplete (missing pmo-beta)" {
		t.Errorf("one of two: %+v %s", s, s.Text())
	}
	put(t, beta, string(render([]byte("---\nname: beta\n---\n\nBeta.\n"), "pmo-beta", "1.2.3")))
	if s := codex(); s.State != StateCurrent || s.Text() != "current" {
		t.Errorf("both: %+v", s)
	}
	put(t, beta, string(render([]byte("old text"), "pmo-beta", "0.1.5")))
	if s := codex(); s.State != StateStale || s.Text() != "stale (0.1.5)" {
		t.Errorf("old beta: %+v %s", s, s.Text())
	}
	put(t, alpha, string(render([]byte("changed text"), "pmo-alpha", "1.2.3")))
	put(t, beta, "my own beta\n")
	if s := codex(); s.State != StateBlocked || s.Text() != "blocked (pmo-beta not written by pmo)" {
		t.Errorf("own beta: %+v %s", s, s.Text())
	}
}

func TestSameVersionWithOtherTextIsStale(t *testing.T) {
	e := machine(t, "codex")
	dir := stateOf(t, e, "codex").Dir
	put(t, filepath.Join(dir, "pmo-alpha", "SKILL.md"), string(render([]byte("edited"), "pmo-alpha", "1.2.3")))
	put(t, filepath.Join(dir, "pmo-beta", "SKILL.md"), string(render([]byte("---\nname: beta\n---\n\nBeta.\n"), "pmo-beta", "1.2.3")))
	if s := stateOf(t, e, "codex"); s.State != StateStale || s.Version != "1.2.3" {
		t.Errorf("%+v", s)
	}
}

func TestAnAgentThatReadsAFolderWithTheSkillsIsServedByIt(t *testing.T) {
	e := machine(t, "cursor")
	if s := stateOf(t, e, "cursor"); s.State != StateMissing {
		t.Fatalf("%+v", s)
	}
	shared := e.home(".cursor", "skills")
	put(t, filepath.Join(shared, "pmo-alpha", "SKILL.md"), string(render([]byte("old"), "pmo-alpha", "0.0.1")))
	s := stateOf(t, e, "cursor")
	if s.State != StateShared || s.By != shared || s.Text() != "served by "+shared {
		t.Errorf("%+v %s", s, s.Text())
	}
	e = machine(t, "gemini")
	put(t, filepath.Join(e.home(".gemini", "skills"), "pmo-beta", "SKILL.md"), "mine")
	if s := stateOf(t, e, "gemini"); s.State != StateMissing {
		t.Errorf("a foreign file in a read folder serves: %+v", s)
	}
}

func TestAnAgentThatIsNotFoundIsNotServedByAFolderItWouldRead(t *testing.T) {
	e := machine(t)
	put(t, filepath.Join(e.home(".gemini", "skills"), "pmo-alpha", "SKILL.md"), string(render([]byte("old"), "pmo-alpha", "0.0.1")))
	if s := stateOf(t, e, "gemini"); s.State != StateNotFound {
		t.Errorf("%+v", s)
	}
}

func TestEverySkillButPmoTakesThePrefix(t *testing.T) {
	for in, want := range map[string]string{"pmo": "pmo", "dashboard": "pmo-dashboard", "pmo-x": "pmo-x"} {
		if got := installedName(in); got != want {
			t.Errorf("installedName(%q) = %q, want %q", in, got, want)
		}
	}
	// A name line below the frontmatter is body text, and stays.
	body := string(render([]byte("---\nname: dashboard\ndescription: d\n---\n\nname: dashboard\n"), "pmo-dashboard", "1"))
	if !strings.HasPrefix(body, "---\nname: pmo-dashboard\ndescription: d\n---\n\nname: dashboard\n") {
		t.Errorf("%s", body)
	}
}
