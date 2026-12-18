package e2e

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestContextualCLIHints(t *testing.T) {
	t.Parallel()
	checkReadHints(t)
	checkTransitionAndBatchHints(t)
	checkRuleDocAndVerifiedAddHints(t)
	checkEvalGateHaltAndReopenHints(t)
	checkQuietSuppression(t)
}

func checkReadHints(t *testing.T) {
	t.Helper()
	p := newProject(t).inProcess()
	p.add("checkpoint", "Ship 1", "--id", "ship-1")

	sumClean := p.pmo("summary")
	if sumClean.code != 0 || !strings.Contains(sumClean.err, "pmo: hint:") || !strings.Contains(sumClean.err, "pmo add bug|issue|feature") {
		t.Fatalf("clean summary hint = %q", sumClean.err)
	}
	p.pmoOK("add", "feature", "Loose feature", "--id", "loose-feat", "--note", "needs check")

	sumUnp := p.pmo("summary")
	if !strings.HasPrefix(sumUnp.err, "pmo: hint: 1 unplanned open — run pmo list --open --schedulable true --owner :none; "+summaryVoiceHint) {
		t.Errorf("summary unplanned hint = %q", sumUnp.err)
	}
	if ib := p.pmo("list", "--note", ":any"); !strings.HasPrefix(ib.err, "pmo: hint: clear resolved notes with pmo set <id> note=; "+shortVoiceHint) {
		t.Errorf("list --note hint = %q", ib.err)
	}
	if ib := p.pmo("list", "--note", ":none"); strings.Contains(ib.err, "note=") {
		t.Errorf("list --note :none hint = %q", ib.err)
	}
	for _, cmd := range [][]string{{"list"}, {"tree"}, {"show", "loose-feat"}, {"find", "Loose"}} {
		r := p.pmo(cmd...)
		if r.code != 0 || !strings.Contains(r.err, voiceHint) {
			t.Errorf("%v hint missing: code=%d err=%q", cmd, r.code, r.err)
		}
	}
	if emptyFind := p.pmo("find", "no-such-match-xyz"); emptyFind.code != 0 || emptyFind.err != "" {
		t.Errorf("empty find emitted unexpected hint: %+v", emptyFind)
	}
}

func checkTransitionAndBatchHints(t *testing.T) {
	t.Helper()
	p := newProject(t).inProcess()
	p.add("checkpoint", "Ship 1", "--id", "ship-1")

	addR := p.pmo("add", "feature", "Alpha", "--id", "alpha")
	if !strings.Contains(addR.err, "pmo plan alpha --in <checkpoint>") || hasVoiceHint(addR.err) {
		t.Errorf("add hint missing: %q", addR.err)
	}
	claimR := p.pmo("set", "alpha", "status=claimed")
	if !strings.Contains(claimR.err, "status=verified") || !strings.Contains(claimR.err, "pmo add bug|issue|feature") || hasVoiceHint(claimR.err) {
		t.Errorf("claimed hint missing: %q", claimR.err)
	}
	noProofR := p.pmo("set", "alpha", "status=verified")
	if !strings.Contains(noProofR.err, "attach proof") {
		t.Errorf("verified-without-proof hint missing: %q", noProofR.err)
	}
	withProofR := p.pmo("set", "alpha", "status=verified", "proof=TestAlpha")
	if !strings.Contains(withProofR.err, `pmo add bug|issue|feature "<title>"`) {
		t.Errorf("verified-with-proof capture hint missing: %q", withProofR.err)
	}

	// JSON stdout stays valid JSON even with hints on stderr.
	jsonR := p.pmo("list", "--json")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(jsonR.out), &rows); err != nil || len(rows) == 0 {
		t.Fatalf("list --json broken by hints: err=%v out=%q", err, jsonR.out)
	}
	if !strings.Contains(jsonR.err, "pmo: hint:") {
		t.Errorf("list --json lost stderr hint: %q", jsonR.err)
	}

	// Batch deduplicates to <= 2 hints and suppresses plan hint when planned in the same batch.
	batchIn := strings.Join([]string{
		`add feature "Beta" --id beta`,
		`plan beta --in ship-1`,
		`add feature "Gamma" --id gamma`,
		`set beta status=claimed`,
		`set gamma status=claimed`,
		`set beta status=verified proof=TestBeta`,
	}, "\n") + "\n"
	batchR := p.pmoIn(batchIn, "batch")
	if batchR.code != 0 {
		t.Fatalf("batch failed: %+v", batchR)
	}
	if got := strings.Count(batchR.err, "pmo: hint:"); got != 2 || hasVoiceHint(batchR.err) {
		t.Errorf("expected 2 deduplicated batch hints, got %d:\n%s", got, batchR.err)
	}
}

func checkRuleDocAndVerifiedAddHints(t *testing.T) {
	t.Helper()
	p := newProject(t).inProcess()

	ruleR := p.pmo("add", "design", "No magic numbers", "--id", "no-magic")
	if ruleR.code != 0 || !strings.Contains(ruleR.err, "pmo add decision") || !strings.Contains(ruleR.err, "shapes no-magic") {
		t.Errorf("add design hint unexpected: %+v", ruleR)
	}
	p.pmoInOK("# Guide\n\nInitial guide text.\n", "add", "doc", "Guide", "--id", "guide", "--path", "GUIDE.md", "--body", "-")
	editR := p.pmo("edit", "guide", "--old", "Initial guide text.", "--new", "Updated guide text.")
	if editR.code != 0 || !strings.Contains(editR.err, "pmo add decision") || !strings.Contains(editR.err, "pmo add bug|issue|task") {
		t.Errorf("doc edit hint unexpected: %+v", editR)
	}
	verAdd := p.pmo("add", "issue", "Quick fix", "--id", "quick-fix", "--status", "verified", "--proof", "TestQuick")
	if verAdd.code != 0 || !strings.Contains(verAdd.err, "pmo add decision") {
		t.Errorf("verified add hint unexpected: %+v", verAdd)
	}
}

func checkEvalGateHaltAndReopenHints(t *testing.T) {
	t.Helper()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add checkpoint "Ship 1" --id ship-1
add eval "Quality bar" --id qual-eval --target "all pass"
link ship-1 must-pass qual-eval
add feature "Feat A" --id feat-a --status verified --proof TestA
add feature "Feat B" --id feat-b --status building
add feature "Feat C" --id feat-c --status building
`, "batch")
	if r := p.pmo("set", "ship-1", "status=verified"); r.code != 0 || !strings.Contains(r.err, "1 must-pass eval(s) linked to ship-1") {
		t.Errorf("expected unmet eval hint on closing checkpoint, got %+v", r)
	}
	p.pmoOK("set", "qual-eval", "result=met", "proof=TestQual")
	if r := p.pmo("set", "ship-1", "status=verified"); r.code != 0 || strings.Contains(r.err, "must-pass eval(s)") {
		t.Errorf("unexpected eval hint once eval is met: %+v", r)
	}
	if r := p.pmo("set", "feat-b", "status=halted"); r.code != 0 || !strings.Contains(r.err, "halted item has no note") {
		t.Errorf("expected halted note hint, got %+v", r)
	}
	if r := p.pmo("set", "feat-c", "status=halted", "note=blocked on vendor"); r.code != 0 || strings.Contains(r.err, "halted item has no note") {
		t.Errorf("unexpected halted note hint when note is provided: %+v", r)
	}
	if r := p.pmo("set", "feat-a", "status=building"); r.code != 0 || !strings.Contains(r.err, "reopened verified item (old proof cleared)") {
		t.Errorf("expected reopened hint, got %+v", r)
	}
}

const (
	shortVoiceHint   = "reply to humans in plain titles (no IDs/CLI)"
	summaryVoiceHint = "reply to humans in plain titles: leave out IDs, numbers, CLI commands and project.pmo; use --no-ids when reading for a person"
	voiceHint        = "pmo: hint: " + shortVoiceHint
)

func hasVoiceHint(stderr string) bool {
	return strings.Contains(stderr, "reply to humans in plain titles")
}

// Nothing turns hints off: -q, --quiet and PMO_QUIET are accepted and silence nothing.
func checkQuietSuppression(t *testing.T) {
	t.Helper()
	p := newProject(t)
	p.add("checkpoint", "Ship 1", "--id", "ship-1")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--quiet", "summary"}, summaryVoiceHint},
		{[]string{"-q", "list"}, shortVoiceHint},
		{[]string{"add", "--quiet", "feature", "Quiet feat", "--id", "quiet-feat"}, "unplanned item"},
		{[]string{"--quiet", "set", "quiet-feat", "status=claimed"}, "claimed work needs verification"},
	} {
		if r := p.pmo(tc.args...); r.code != 0 || !strings.Contains(r.err, tc.want) {
			t.Errorf("%v silenced the hint: %+v", tc.args, r)
		}
	}
	for _, env := range []string{"PMO_QUIET=1", "PMO_QUIET=true"} {
		if r := runEnv(p.dir, []string{env}, pmoBin, "show", "quiet-feat"); r.code != 0 || !strings.HasPrefix(r.err, voiceHint) {
			t.Errorf("%s silenced the hint: %+v", env, r)
		}
	}
}

func TestHelpAndSummaryCarryPlainLanguageGuidance(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	if got := p.pmoOK("help"); strings.Count(got, "for people: use plain language and titles only") != 1 || !strings.Contains(got, "use --no-ids when reading for a person") {
		t.Errorf("global help lacks the full guidance: %s", got)
	}
	if got := p.pmoOK("help", "list"); strings.Contains(got, "for people:") {
		t.Errorf("command help repeats the guidance: %s", got)
	}
	if r := p.pmo("summary"); r.code != 0 || strings.Count(r.err, summaryVoiceHint) != 1 {
		t.Errorf("an empty project's summary needs the anchor: %+v", r)
	}
}

func TestTheVoiceHintFollowsTheIDsAnOutputShows(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("checkpoint", "Ship 1", "--id", "ship-1")
	p.add("feature", "Loose feature", "--id", "loose", "--tag", "core")
	p.add("doc", "Manual", "--path", "MANUAL.md")
	shows := [][]string{
		{"list"},
		{"list", "--json"},
		{"tree"},
		{"show", "loose"},
		{"show", "loose", "--json"},
		{"list", "--note", ":none"},
		{"find", "Loose"},
		{"docs"},
		{"docs", "--json"},
	}
	wantVoiceHint(t, p, shows)
	for _, args := range [][]string{
		{"set", "loose", "summary=s"},
		{"link", "ship-1", "delivers", "loose"},
	} {
		if r := p.pmo(args...); r.code != 0 || hasVoiceHint(r.err) {
			t.Errorf("%v: exit %d, a write needs no plain-title cue: %q", args, r.code, r.err)
		}
	}
	hidden := [][]string{
		{"list", "--no-ids"},
		{"tree", "--no-ids"},
		{"show", "loose", "--no-ids"},
		{"summary", "--no-ids"},
		{"list", "--note", ":none", "--no-ids"},
		{"find", "Loose", "--no-ids"},
		{"list", "--by", "tag,kind", "--count"},
		{"list", "--by", "tag,kind", "--count", "--no-ids"},
		{"version"},
		{"find", "nothing-like-it"},
	}
	wantNoVoiceHint(t, p, hidden)
	if r := p.pmo("summary", "--no-ids"); !strings.HasPrefix(r.err, "pmo: hint: spotted a gap?") {
		t.Errorf("summary --no-ids lost its own hint: %q", r.err)
	}
	wantVoiceHintInHistory(t, p)
	p.pmoOK("upgrade")
	if r := p.pmo("docs", "--leave", "NOTES.md"); r.code != 0 || hasVoiceHint(r.err) {
		t.Errorf("docs --leave is a write: %+v", r)
	}
}

// wantVoiceHint runs each command and wants the plain-language hint once.
func wantVoiceHint(t *testing.T, p *project, cmds [][]string) {
	t.Helper()
	for _, args := range cmds {
		if r := p.pmo(args...); r.code != 0 || strings.Count(r.err, shortVoiceHint) != 1 {
			t.Errorf("%v: exit %d, want the hint once: %q", args, r.code, r.err)
		}
	}
}

// wantNoVoiceHint runs each command and wants neither the plain-language hint nor an ID in the output.
func wantNoVoiceHint(t *testing.T, p *project, cmds [][]string) {
	t.Helper()
	for _, args := range cmds {
		r := p.pmo(args...)
		if r.code != 0 || hasVoiceHint(r.err) {
			t.Errorf("%v: exit %d, want no plain-language hint: %q", args, r.code, r.err)
		}
		if strings.Contains(r.out, "loose") || strings.Contains(r.out, "ship-1") {
			t.Errorf("%v shows an ID:\n%s", args, r.out)
		}
	}
}

// wantVoiceHintInHistory wants the hint of diff and history to follow the items their changes name.
func wantVoiceHintInHistory(t *testing.T, p *project) {
	t.Helper()
	// a change of an item names its ID; the history of one item names none unless a change names another item
	p.commitAt(int(time.Now().Unix()) - 100)
	p.pmoOK("set", "loose", "summary=other")
	if r := p.pmo("diff"); r.code != 0 || !strings.HasPrefix(r.err, voiceHint) {
		t.Errorf("diff: exit %d %q", r.code, r.err)
	}
	// the checkpoint says its delivery link on the item it delivers, so its history names no other item
	if r := p.pmo("history", "ship-1"); r.code != 0 || hasVoiceHint(r.err) {
		t.Errorf("history with no other item: exit %d %q", r.code, r.err)
	}
	p.pmoOK("link", "loose", "relates", "ship-1")
	p.commitAt(int(time.Now().Unix()) - 50)
	if r := p.pmo("history", "loose"); r.code != 0 || !strings.HasPrefix(r.err, voiceHint) {
		t.Errorf("history with a link: exit %d %q", r.code, r.err)
	}
}

func TestBatchUIHintsFollowTheFinalLinks(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "Save changes")
	r := p.pmoIn(`
add story "Save a draft"
add screen "Draft editor"
link save-a-draft covers save-changes
link draft-editor draws save-a-draft
rename draft-editor composer
`, "batch")
	if r.code != 0 || strings.Contains(r.err, "link what the story covers") || strings.Contains(r.err, "link draws/leads-to/used-in") || !strings.Contains(r.err, "attach visuals") {
		t.Fatalf("links in the final batch state should remove only the link advice: %+v", r)
	}
	r = p.pmoIn(`
add story "Publish a draft"
add screen "Publish editor"
link publish-a-draft covers save-changes
link publish-editor draws publish-a-draft
unlink publish-a-draft covers save-changes
unlink publish-editor draws publish-a-draft
`, "batch", "--dry-run")
	if r.code != 0 || !strings.Contains(r.err, "link what the story covers") || !strings.Contains(r.err, "link draws/leads-to/used-in") {
		t.Fatalf("links removed before the batch ends should still be suggested: %+v", r)
	}
}

// --no-ids says a link and a reference in a body by the title they lead to, and names no number.
func TestNoIDsSaysItemsByTheirTitles(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.add("checkpoint", "Ship one", "--id", "ship-1")
	p.add("feature", "Loose feature", "--id", "loose")
	p.pmoOK("link", "ship-1", "delivers", "loose")
	p.pmoIn("Needs [[ship-1]] first.", "set", "loose", "--body", "-")
	want := "feature\ntitle:    Loose feature\nstatus:   💭 idea\n" +
		"facts:    open_blockers=0  owner=Ship one  owner_via=-  schedulable=true  evidence=-  away=false\n" +
		"links:\n  delivered-by  Ship one\n" +
		"context:\n  work:\n    checkpoint  💭 idea  Ship one  phase planning\n  decisions: none\n  rules: none\n  waits on: none\n" +
		"  holds back: none\n  checks: none\n  named in its text:\n    checkpoint  💭 idea  Ship one\n" +
		"\nNeeds Ship one first.\n"
	if got := p.pmoOK("show", "loose", "--no-ids"); got != want {
		t.Errorf("show --no-ids:\n%s\nwant:\n%s", got, want)
	}
	if got := p.pmoOK("list", "--no-ids"); got != "idea  -  checkpoint  Ship one\nidea  -  feature  Loose feature\n" {
		t.Errorf("list --no-ids:\n%s", got)
	}
	if got := p.pmoOK("tree", "--no-ids", "--titles"); got != "💭 Ship one  0 of 1 verified\n💭 Loose feature\n" {
		t.Errorf("tree --no-ids:\n%s", got)
	}
}

func TestFindHidesReferencesBeforeHighlightingAndClipping(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	long := strings.Repeat("private-", 4) + "needle"
	p.add("feature", "Save changes", "--id", "keep-files")
	p.add("feature", "Publish report", "--id", long)
	p.pmoInOK("See [[keep-files]], then [[keep-files]].", "add", "task", "Review", "--body", "-")
	prefix := strings.Repeat("前", 40)
	p.pmoInOK("Finish [[keep-files]] before "+prefix+"[["+long+"]].", "add", "task", "Publish", "--body", "-")
	for query, want := range map[string]string{
		"files":  "See «Save changes», then «Save changes».",
		"needle": "Finish Save changes before " + prefix + "«Publish report».",
		"finish": "«Finish» Save changes before " + prefix + "Publish report.",
	} {
		r := p.pmo("find", "--no-ids", "--kind", "task", query)
		if r.code != 0 || r.err != "" || !strings.Contains(r.out, want) {
			t.Errorf("%s: %+v", query, r)
		}
		for _, id := range []string{"[[", "]]", "private-", "keep-", "missing-"} {
			if strings.Contains(r.out, id) {
				t.Errorf("found %q in %s", id, r.out)
			}
		}
	}
	wantAll(t, p.pmoOK("find", "files", "--json"), "[[keep-«files»]]")
}

// A command that cannot say its output without IDs refuses --no-ids and says why, and so does --json.
func TestNoIDsIsRefusedWhereIDsCannotGo(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "Loose feature", "--id", "loose")
	for _, args := range [][]string{
		{"history", "loose"},
		{"diff"},
		{"check"},
		{"conflicts"},
		{"text"},
		{"set", "loose", "title=x"},
		{"batch"},
		{"list", "--json"},
	} {
		r := p.pmo(append(args, "--no-ids")...)
		if r.code != 2 || !strings.Contains(r.err, "--no-ids") {
			t.Errorf("%v --no-ids: exit %d %q", args, r.code, r.err)
		}
	}
	if got := p.read("project.pmo"); strings.Contains(got, "title: x") {
		t.Error("a refused set changed the store")
	}
}

// A task added under a planned feature is covered by the feature's checkpoint, so the hint does not call it unplanned,
// alone or in a batch that plans its parent, as the list of the open unplanned does not list it; a task under nothing still
// gets the hint.
func TestAnAddedChildOfPlannedWorkIsNotCalledUnplanned(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoOK("add", "feature", "F", "--id", "ff")
	p.pmoOK("add", "checkpoint", "C", "--id", "cc")
	p.pmoOK("plan", "ff", "--in", "cc")
	if r := p.pmo("add", "task", "T", "--id", "tt", "--in", "ff"); r.code != 0 || strings.Contains(r.err, "unplanned") {
		t.Errorf("a task under a planned feature: %+v", r)
	}
	if r := p.pmoIn("add feature G --id gg\nplan gg --in cc\nadd task U --id uu --in gg\n", "batch"); r.code != 0 || strings.Contains(r.err, "unplanned") {
		t.Errorf("a batch that plans the parent: %+v", r)
	}
	if got := p.pmoOK(unplannedList...); strings.Contains(got, "tt") || strings.Contains(got, "uu") {
		t.Errorf("the open unplanned:\n%s", got)
	}
	if r := p.pmo("add", "task", "Loose", "--id", "loose"); !strings.Contains(r.err, "unplanned item — schedule with pmo plan loose --in <checkpoint>") {
		t.Errorf("a task under nothing: %+v", r)
	}
}

// An item put under a checkpoint is refused, since a checkpoint delivers its work by a link, and the refusal says how
// to schedule it instead, for add and for move alike; nothing is scheduled by itself, and a batch that does what the
// refusal says puts the item in the checkpoint. Under a kind that delivers nothing the refusal says the rule alone. A
// task, which may sit anywhere, may sit under a checkpoint too, and the hint says that this is not its work and names
// that checkpoint to plan it in.
func TestAnItemPutUnderACheckpointIsToldHowToScheduleIt(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoOK("add", "checkpoint", "C", "--id", "cc")
	p.pmoOK("add", "milestone", "M", "--id", "mm")
	tell := "a checkpoint delivers its work by a link, and an item under it is not its work, so put crash where it may sit and run pmo plan crash --in cc, or both in one pmo batch"
	if r := p.pmo("add", "bug", "Crash", "--in", "cc"); r.code != 1 || !strings.Contains(r.err, tell) {
		t.Errorf("add under a checkpoint: %+v", r)
	}
	if r := p.pmo("add", "bug", "Crash", "--in", "mm"); r.code != 1 || strings.Contains(r.err, "pmo plan") {
		t.Errorf("add under a milestone: %+v", r)
	}
	// a decision is never done, so a checkpoint that delivers it would only refer to it: the refusal says the rule alone
	if r := p.pmo("add", "decision", "Pick one", "--in", "cc"); r.code != 1 || strings.Contains(r.err, "pmo plan") {
		t.Errorf("a decision under a checkpoint: %+v", r)
	}
	p.pmoOK("add", "bug", "Crash", "--id", "crash")
	if r := p.pmo("move", "crash", "--in", "cc"); r.code != 1 || !strings.Contains(r.err, tell) {
		t.Errorf("move under a checkpoint: %+v", r)
	}
	if got := p.pmoOK("list", "--from", "cc", "--follow", "delivers", "--depth", "1", "--json"); got != "[]\n" {
		t.Errorf("a refusal scheduled something: %q", got)
	}
	if r := p.pmo("add", "task", "Under", "--in", "cc", "--id", "under"); r.code != 0 || !strings.Contains(r.err, "it sits under cc, which delivers only what it links; schedule it there with pmo plan under --in cc") {
		t.Errorf("a task under a checkpoint: %+v", r)
	}
	if r := p.pmo("add", "bug", "Crash", "--checkpoint", "cc"); r.code != 2 || !strings.Contains(r.err, "add puts the item in no checkpoint: run pmo plan <id> --in <checkpoint> after it") {
		t.Errorf("add --checkpoint: %+v", r)
	}
	p.pmoIn("add bug \"Crash two\" --id crash-two\nplan crash-two --in cc\n", "batch")
	wantLines(t, p.pmoOK("list", "--from", "cc", "--follow", "delivers", "--depth", "1", "--titles"), "crash-two  Crash two")
}
