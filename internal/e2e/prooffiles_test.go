package e2e

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The evidence files of the proofs below. widget.js is a real folder whose name ends in a file extension, and the
// quoted path is how older proofs named the files they rest on.
var evidenceFiles = []string{"docs/result.md", "docs/quoted-result.md", "widget.js/results.md"}

func TestProofFileFollowsGitsUnicodeSpelling(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.git("config", "core.precomposeunicode", "true")
	const stored = "docs/résumé.md"
	const copied = "docs/re\u0301sume\u0301.md"
	const folder = "docs/cafe\u0301.md"
	p.writeEvidence(stored)
	p.writeEvidence("docs/café.md/inside.md")
	p.pmoOK("add", "task", "Original", "--status", "verified", "--proof", stored)
	p.pmoOK("add", "task", "Copied", "--status", "verified", "--proof", copied)
	p.pmoOK("add", "task", "Folder", "--status", "verified", "--proof", folder)
	p.pmoOK("add", "task", "Other", "--status", "verified", "--proof", "docs/re\u0301sultat.md")
	p.commitAt(1_765_000_000)
	p.expectMissing(nil)
	p.remove(stored)
	want := map[string][]string{"original": {stored}}
	if runtime.GOOS == "darwin" {
		want["copied"] = []string{copied}
	}
	p.expectMissing(want)
	p.git("config", "core.precomposeunicode", "false")
	p.expectMissing(map[string][]string{"original": {stored}})
	p.writeEvidence(stored)
	p.expectMissing(nil)
}

// Proof reminders follow real files through deletion and restoration: each deleted file is named under each proof that
// names it, in text and in JSON alike, a present or restored file is quiet, and a rejected input that never existed
// stays quiet throughout, alone in a proof or beside real evidence.
func TestProofRemindersFollowDeletionAndRestoration(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	for _, f := range evidenceFiles {
		p.writeEvidence(f)
	}
	p.pmoInOK(`
add task "Plain" --id plain --status verified --proof "reviewed docs/result.md"
add task "Quoted" --id quoted --status verified --proof "reviewed \"docs/quoted-result.md\""
add task "Suffixed folder" --id suffixed --status verified --proof "reviewed widget.js/results.md"
add task "Rejected input" --id rejected --status verified --proof "refused Guides.md/index.md"
add task "Mixed" --id mixed --status verified --proof "refused Guides.md/index.md; reviewed docs/result.md"
`, "batch")
	p.commitAt(1_765_000_000)
	byProof := map[string][]string{
		"docs/result.md":        {"mixed", "plain"},
		"docs/quoted-result.md": {"quoted"},
		"widget.js/results.md":  {"suffixed"},
	}
	p.expectMissing(nil)
	for _, f := range evidenceFiles {
		p.remove(f)
		p.expectMissing(missingUnder(byProof, f))
		p.writeEvidence(f)
	}
	for _, f := range evidenceFiles {
		p.remove(f)
	}
	p.expectMissing(missingUnder(byProof, evidenceFiles...))
	for _, f := range evidenceFiles {
		p.writeEvidence(f)
	}
	p.expectMissing(nil)
	if _, err := os.Stat(filepath.Join(p.dir, "widget.js")); err != nil {
		t.Fatalf("the folder with a suffix is kept on disk: %v", err)
	}
}

// missingUnder says which files each proof should name as missing when the files are gone.
func missingUnder(byProof map[string][]string, gone ...string) map[string][]string {
	out := map[string][]string{}
	for _, f := range gone {
		for _, id := range byProof[f] {
			out[id] = append(out[id], f)
		}
	}
	return out
}

// writeEvidence writes a file of evidence, with the folders it needs.
func (p *project) writeEvidence(name string) {
	p.t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(p.dir, name)), 0o750); err != nil {
		p.t.Fatal(err)
	}
	p.write(name, "evidence\n")
}

func (p *project) remove(name string) {
	p.t.Helper()
	if err := os.Remove(filepath.Join(p.dir, name)); err != nil {
		p.t.Fatal(err)
	}
}

// expectMissing checks that the reminders of check name the missing files under each proof, and nothing else, in
// JSON and in text alike.
func (p *project) expectMissing(want map[string][]string) {
	p.t.Helper()
	got := p.proofReminder(goneText)
	if got == nil {
		got = map[string][]string{}
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		p.t.Errorf("JSON names %v, want %v", got, want)
	}
	text := p.reminders()
	for id, files := range want {
		if line := id + " (" + strings.Join(files, ", ") + ")"; !strings.Contains(text, line) {
			p.t.Errorf("text lacks %q:\n%s", line, text)
		}
	}
	if len(want) == 0 && strings.Contains(text, "proof names a test or file") {
		p.t.Errorf("text names a file while none is missing:\n%s", text)
	}
	if strings.Contains(text, "Guides.md") {
		p.t.Errorf("the rejected input was named:\n%s", text)
	}
}

// The history of a shallow clone stops at its cut, so the audit cannot tell evidence deleted before the cut from an
// input that git never held. It names both there as absent files that git cannot place, apart from the files it knows
// are gone; a full clone of the same project names the deleted evidence alone, as gone.
func TestAShallowCloneStillNamesADeletedProofFile(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add task "Plain" --id plain --status verified --proof "reviewed docs/result.md"
add task "Rejected input" --id rejected --status verified --proof "refused Guides.md/index.md"
`, "batch")
	p.commitAt(1_765_000_000)
	p.deleteCommitted("docs/result.md")
	p.git("commit", "-q", "-a", "-m", "drop the evidence")
	p.cloneOf(false).expectMissing(map[string][]string{"plain": {"docs/result.md"}})
	p.cloneOf(false).withNoBranch().expectMissing(map[string][]string{"plain": {"docs/result.md"}})
	orphan := p.cloneOf(false)
	orphan.git("checkout", "-q", "--orphan", "fresh")
	orphan.expectMissing(map[string][]string{"plain": {"docs/result.md"}})
	shallow := p.cloneOf(true)
	if got := shallow.proofReminder(unplacedText); !maps.EqualFunc(got, map[string][]string{"plain": {"docs/result.md"}, "rejected": {"Guides.md/index.md"}}, slices.Equal) {
		t.Errorf("shallow clone: %v", got)
	}
	if got := shallow.proofReminder(goneText); len(got) > 0 {
		t.Errorf("a shallow clone named as gone: %v", got)
	}
}

// Before the first commit there is no history, and an absent file a proof names is one that git cannot place.
func TestBeforeTheFirstCommitAnAbsentProofFileIsNamed(t *testing.T) {
	skipIfPacked(t, "init creates its own project with the default format")
	t.Parallel()
	p := newProject(t)
	p.git("init", "-q", "--initial-branch=fresh", "fresh")
	fresh := &project{t: t, dir: filepath.Join(p.dir, "fresh")}
	fresh.pmoOK("init")
	fresh.pmoOK("add", "task", "Plain", "--id", "plain", "--status", "verified", "--proof", "reviewed docs/result.md")
	if got := fresh.proofReminder(unplacedText); !slices.Equal(got["plain"], []string{"docs/result.md"}) {
		t.Errorf("before the first commit: %v", got)
	}
}

// The texts of the two reminders about the files of a proof.
const (
	goneText     = "proof names a test or file that was not found"
	unplacedText = "proof names an absent file, and git here cannot tell whether it was ever committed"
)

// proofReminder reads from the JSON of check the files that one reminder names under each item.
func (p *project) proofReminder(text string) map[string][]string {
	p.t.Helper()
	var rems []struct {
		Text   string              `json:"text"`
		Others map[string][]string `json:"others"`
	}
	if err := json.Unmarshal([]byte(p.pmoOK("check", "--reminders", "--json")), &rems); err != nil {
		p.t.Fatal(err)
	}
	for _, r := range rems {
		if r.Text == text {
			return r.Others
		}
	}
	return nil
}

// withNoBranch leaves the clone on its commit with no branch, tag or remote, as a CI job that fetches one commit by
// its hash into an empty repository is: its history is whole, though no ref names it.
func (p *project) withNoBranch() *project {
	p.t.Helper()
	p.git("checkout", "-q", "--detach")
	for ref := range strings.FieldsSeq(p.git("for-each-ref", "--format=%(refname)")) {
		p.git("update-ref", "-d", ref)
	}
	if refs := p.git("for-each-ref"); refs != "" {
		p.t.Fatalf("refs left: %s", refs)
	}
	return p
}

// cloneOf clones the project into a folder of its own, whole or with a depth of one commit, as CI often checks out.
func (p *project) cloneOf(shallow bool) *project {
	p.t.Helper()
	dir := filepath.Join(p.t.TempDir(), "clone")
	args := []string{"clone", "-q", "file://" + p.dir, dir}
	if shallow {
		args = append(args, "--depth", "1")
	}
	p.git(args...)
	return &project{t: p.t, dir: dir}
}

// A deleted evidence file is named whatever its name and whatever took the place of its folder: git gives a name with
// an accent quoted unless asked for it as it is, and a file under a folder that became a file is gone as well.
func TestADeletedProofFileIsNamedWhateverItsNameOrFolder(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.writeEvidence("notes/run.md")
	p.pmoInOK(`
add task "Accented" --id accented --status verified --proof "the run in docs/résultat.md"
add task "Folder" --id folder --status verified --proof "the run in notes/run.md"
`, "batch")
	p.commitAt(1_765_000_000)
	p.deleteCommitted("docs/résultat.md")
	p.expectMissing(map[string][]string{"accented": {"docs/résultat.md"}})
	p.remove("notes/run.md")
	p.remove("notes")
	p.write("notes", "a file where the folder was\n")
	p.expectMissing(map[string][]string{"accented": {"docs/résultat.md"}, "folder": {"notes/run.md"}})
}
