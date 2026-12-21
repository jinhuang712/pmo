package e2e

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// waitsProject is the shared three-checkpoint example: Prepare, Review and Publish on one road, Publish waiting for
// Prepare alone, a release shipping Review and Publish, Prepare delivering Export, and an open discussion blocking it.
func waitsProject(t *testing.T) *project {
	t.Helper()
	p := shipsOnlyProject(t)
	p.pmoInOK(`
link v1 waits-for publish
link v1 waits-for review
add feature Export --id export --status agreed
plan export --in prepare
add task "Quote titles" --id quote --in export --status agreed
add issue "Which format?" --id format --class discussion
link format blocks export
`, "batch")
	return p
}

// facts reads one derived fact of the open road items as id=value lines.
func roadFacts(t *testing.T, p *project, fact string) string {
	t.Helper()
	got := p.pmoOK("--no-ids", "list", "--kind", "checkpoint,milestone,release", "--open", "--titles", "--select", fact)
	return got
}

// A derived fact reads the road from its waits: the order of the road is no wait between checkpoints, so Review can
// start beside Prepare, and only finishing Prepare frees Publish. A milestone on the way counts and passes the wait
// on, with the checkpoints before it on the road; a verified stop ends a wait, a reopened one brings it back, and a
// cycle has no depth.
func TestDerivedFactsReadTheWaits(t *testing.T) {
	t.Parallel()
	p := waitsProject(t).inProcess()
	start := p.pmoOK("list", "--kind", "checkpoint", "--open", "--open-waits", "0", "--titles")
	if start != "prepare  Prepare\nreview  Review\n" {
		t.Errorf("the checkpoints with no open wait:\n%s", start)
	}
	if got := roadFacts(t, p, "open_waits,road_depth"); got != "Prepare  open_waits=0  road_depth=1\nReview  open_waits=0  road_depth=1\nPublish  open_waits=1  road_depth=2\nv1  open_waits=2  road_depth=3\n" {
		t.Errorf("before either is done:\n%s", got)
	}
	p.pmoOK("set", "review", "status=verified", "proof=a run")
	if got := p.pmoOK("list", "--kind", "checkpoint", "--open", "--open-waits", "0", "--titles"); got != "prepare  Prepare\n" {
		t.Errorf("Review done first leaves Publish waiting:\n%s", got)
	}
	p.pmoOK("set", "review", "status=agreed")
	p.pmoOK("set", "prepare", "status=verified", "proof=a run")
	if got := p.pmoOK("list", "--kind", "checkpoint", "--open", "--open-waits", "0", "--titles"); got != "review  Review\npublish  Publish\n" {
		t.Errorf("Prepare done first frees Publish:\n%s", got)
	}
	p.pmoOK("set", "prepare", "status=building")
	if got := p.pmoOK("list", "--open-waits", "1", "--titles"); got != "publish  Publish\n" {
		t.Errorf("a reopened wait does not come back:\n%s", got)
	}
	p.pmoInOK(`
add milestone Gate --id gate --before publish
link publish waits-for gate
link gate waits-for review
`, "batch")
	if got := p.pmoOK("list", "--kind", "checkpoint", "--select", "open_waits,road_depth", "--titles", "--open", "--open-waits", ":any"); got != "publish  Publish  open_waits=3  road_depth=3\n" {
		t.Errorf("a milestone on the way:\n%s", got)
	}
	p.pmoOK("link", "prepare", "waits-for", "publish")
	got := p.pmoOK("list", "--open", "--wait-cycle", "true", "--select", "road_depth", "--titles")
	if got != "prepare  Prepare  road_depth=-\ngate  Gate  road_depth=-\npublish  Publish  road_depth=-\n" {
		t.Errorf("a cycle:\n%s", got)
	}
	if got := p.pmoOK("list", "--kind", "checkpoint", "--open", "--wait-cycle", "false", "--titles"); got != "review  Review\n" {
		t.Errorf("Review is in no cycle:\n%s", got)
	}
	// road_depth is never 0, so :none keeps what is in or behind a cycle and what is not on the road, and says so
	if got := p.pmoOK("list", "--kind", "checkpoint,milestone,feature", "--road-depth", ":none", "--titles"); got != "prepare  Prepare\ngate  Gate\npublish  Publish\nexport  Export\n" {
		t.Errorf("--road-depth :none:\n%s", got)
	}
	if r := p.pmo("list", "--road-depth", "x"); r.code != 2 || !strings.Contains(r.err, "takes a count, :none for an item in or behind a cycle of waits or not on the road, or :any for any count") {
		t.Errorf("--road-depth x: exit %d\n%s", r.code, r.err)
	}
}

// The facts of work: what blocks an item now, the checkpoint that owns it through the item above it, and a
// checkpoint's phase; in JSON under their names, and refused when a value does not fit.
func TestDerivedFactsOfWork(t *testing.T) {
	t.Parallel()
	p := waitsProject(t).inProcess()
	if got := p.pmoOK("list", "--open", "--open-blockers", ":any", "--select", "open_blockers", "--titles"); got != "export  Export  open_blockers=1\n" {
		t.Errorf("open blockers:\n%s", got)
	}
	if got := p.pmoOK("list", "--owner", "prepare", "--titles"); got != "export  Export\nquote  Quote titles\n" {
		t.Errorf("the work that Prepare owns:\n%s", got)
	}
	if got := p.pmoOK("list", "--kind", "task,feature,issue", "--open", "--owner", ":none", "--titles"); got != "format  Which format?\n" {
		t.Errorf("open work that no checkpoint owns:\n%s", got)
	}
	if got := p.pmoOK("list", "--kind", "checkpoint", "--json", "--select", "id,phase,open_waits"); !strings.Contains(got, `{"id":"publish","phase":"planning","open_waits":1}`) {
		t.Errorf("JSON: %s", got)
	}
	for _, args := range [][]string{
		{"list", "--open-waits", "some"},
		{"list", "--wait-cycle", ":none"},
		{"list", "--phase", "done"},
		{"list", "--select", "title,open_wait"},
	} {
		if r := p.pmo(args...); r.code != 2 {
			t.Errorf("%v is not refused: %+v", args, r)
		}
	}
}

func TestDirectGapsMatchesSummaryEvidenceAndCheck(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add module Core --id core --path core
add taskset "Standing review" --id standing-rev --on checkpoint
add feature "Root unproven" --id root-gap --status verified
add checkpoint "Core standing" --id core-cp --in core --status verified
add feature "Core blocked" --id core-blk --in core --status verified --proof TestBlk
add bug "Open blocker" --id bug-open --in core
link bug-open blocks core-blk
add feature "Core clean" --id core-ok --in core --status verified --proof TestOK
add feature "Put away" --id shelved --in core --status not-planned
add decision "Note choice" --id choice
`, "batch")
	sum := p.pmoOK("summary")
	wantAll(t, sum,
		"  evidence in the whole project: 3 verified items with direct gaps today (1 only in standing checks; run pmo list --status verified --direct-gaps :any)\n",
		"  evidence: 2 verified items with direct gaps today (1 only in standing checks; run pmo list --status verified --direct-gaps :any --in core)\n")
	lines := regexp.MustCompile(`(?m)^  evidence(?: in the whole project)?: (\d+) verified items? with direct gaps today \((?:[^;]+; )?run ([^)]+)\)$`).FindAllStringSubmatch(sum, -1)
	if len(lines) != 2 {
		t.Fatalf("evidence lines in summary:\n%s", sum)
	}
	for _, m := range lines {
		if got := strconv.Itoa(rowsListed(runLine(t, p, m[2]).out)); got != m[1] {
			t.Errorf("%s: %s rows, summary counted %s", m[2], got, m[1])
		}
	}
	wantAll(t, p.pmoOK("summary", "--no-ids"), "run pmo list --status verified --direct-gaps :any --in <module>")
	if got := p.pmoOK("list", "--status", "verified", "--direct-gaps", "0", "--titles", "--select", "direct_gaps"); got != "core-ok  Core clean  direct_gaps=0\n" {
		t.Errorf("verified with 0 gaps:\n%s", got)
	}
	if got := p.pmoOK("list", "--direct-gaps", ":any", "--titles"); strings.Contains(got, "shelved") || strings.Contains(got, "choice") {
		t.Errorf("away or stateless items should have no direct_gaps:\n%s", got)
	}
	// Normalized numeric values match identically, and direct_gaps agrees with `pmo check <id> --json`.
	if got := p.pmoOK("list", "--status", "verified", "--direct-gaps", "01", "--titles"); !strings.Contains(got, "core-blk") {
		t.Errorf("normalized --direct-gaps 01:\n%s", got)
	}
	assertDirectGapsMatchCheck(t, p, "root-gap", "core-cp", "core-blk", "core-ok")
	p.pmoOK("set", "bug-open", "status=verified", "proof=TestResolved")
	assertDirectGapsMatchCheck(t, p, "core-blk")
}

func assertDirectGapsMatchCheck(t *testing.T, p *project, ids ...string) {
	t.Helper()
	var rows []struct {
		ID         string `json:"id"`
		DirectGaps int    `json:"direct_gaps"`
	}
	if err := json.Unmarshal([]byte(p.pmoOK("list", "--json", "--select", "id,direct_gaps")), &rows); err != nil {
		t.Fatalf("list json: %v", err)
	}
	byID := map[string]int{}
	for _, r := range rows {
		byID[r.ID] = r.DirectGaps
	}
	for _, id := range ids {
		res := p.pmo("check", id, "--json")
		var ck struct {
			Gaps []any `json:"gaps"`
		}
		if err := json.Unmarshal([]byte(res.out), &ck); err != nil {
			t.Fatalf("check %s json: %v (%s)", id, err, res.out)
		}
		if byID[id] != len(ck.Gaps) {
			t.Errorf("%s: direct_gaps=%d, check gaps=%d", id, byID[id], len(ck.Gaps))
		}
	}
}
