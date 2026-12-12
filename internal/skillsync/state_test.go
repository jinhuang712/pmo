package skillsync

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTheVersionStandsInATrailingCommentAndTheFrontmatterIsUntouched(t *testing.T) {
	src := []byte("---\nname: alpha\n---\n\nAlpha.\n")
	got := string(render(src, "1.2.3"))
	if !strings.HasPrefix(got, string(src)) {
		t.Errorf("the rendered file changes the text:\n%s", got)
	}
	if !strings.HasSuffix(got, "\n<!-- pmo-skill: 1.2.3 -->\n") {
		t.Errorf("no trailing version comment:\n%s", got)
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
	alpha := filepath.Join(codex().Dir, "alpha", "SKILL.md")
	beta := filepath.Join(codex().Dir, "beta", "SKILL.md")
	if s := codex(); s.State != StateMissing || s.Text() != "missing" {
		t.Fatalf("empty: %+v", s)
	}
	put(t, alpha, string(render([]byte("---\nname: alpha\n---\n\nAlpha.\n"), "1.2.3")))
	if s := codex(); s.State != StateIncomplete || s.Text() != "incomplete (missing beta)" {
		t.Errorf("one of two: %+v %s", s, s.Text())
	}
	put(t, beta, string(render([]byte("---\nname: beta\n---\n\nBeta.\n"), "1.2.3")))
	if s := codex(); s.State != StateCurrent || s.Text() != "current" {
		t.Errorf("both: %+v", s)
	}
	put(t, beta, string(render([]byte("old text"), "0.1.5")))
	if s := codex(); s.State != StateStale || s.Text() != "stale (0.1.5)" {
		t.Errorf("old beta: %+v %s", s, s.Text())
	}
	put(t, alpha, string(render([]byte("changed text"), "1.2.3")))
	put(t, beta, "my own beta\n")
	if s := codex(); s.State != StateBlocked || s.Text() != "blocked (beta not written by pmo)" {
		t.Errorf("own beta: %+v %s", s, s.Text())
	}
}

func TestSameVersionWithOtherTextIsStale(t *testing.T) {
	e := machine(t, "codex")
	dir := stateOf(t, e, "codex").Dir
	put(t, filepath.Join(dir, "alpha", "SKILL.md"), string(render([]byte("edited"), "1.2.3")))
	put(t, filepath.Join(dir, "beta", "SKILL.md"), string(render([]byte("---\nname: beta\n---\n\nBeta.\n"), "1.2.3")))
	if s := stateOf(t, e, "codex"); s.State != StateStale || s.Version != "1.2.3" {
		t.Errorf("%+v", s)
	}
}

func TestAnAgentThatReadsAFolderWithTheSkillsIsServedByIt(t *testing.T) {
	e := machine(t, "cursor")
	if s := stateOf(t, e, "cursor"); s.State != StateMissing {
		t.Fatalf("%+v", s)
	}
	shared := e.home(".agents", "skills")
	put(t, filepath.Join(shared, "alpha", "SKILL.md"), string(render([]byte("old"), "0.0.1")))
	s := stateOf(t, e, "cursor")
	if s.State != StateShared || s.By != shared || s.Text() != "served by "+shared {
		t.Errorf("%+v %s", s, s.Text())
	}
	e = machine(t, "gemini")
	put(t, filepath.Join(e.home(".gemini", "skills"), "beta", "SKILL.md"), "mine")
	if s := stateOf(t, e, "gemini"); s.State != StateMissing {
		t.Errorf("a foreign file in a read folder serves: %+v", s)
	}
}

func TestAnAgentThatIsNotFoundIsNotServedByAFolderItWouldRead(t *testing.T) {
	e := machine(t)
	put(t, filepath.Join(e.home(".agents", "skills"), "alpha", "SKILL.md"), string(render([]byte("old"), "0.0.1")))
	if s := stateOf(t, e, "cursor"); s.State != StateNotFound {
		t.Errorf("%+v", s)
	}
}
