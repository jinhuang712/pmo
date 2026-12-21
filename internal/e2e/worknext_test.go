package e2e

import (
	"strings"
	"testing"
)

// When nothing comes next in the current checkpoint, the summary says why: the work that is left has no order, or
// every open item of it is blocked, even by an item that no checkpoint plans. Once the order is said, the item is
// next, and work that stands still gives no line.
func TestTheSummarySaysWhyNothingComesNext(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint Prepare --id prepare
add feature Export --id export --status agreed
link prepare delivers export
add issue Format --id format
`, "batch")
	nextOf := func() string {
		for line := range strings.SplitSeq(p.pmoOK("summary"), "\n") {
			if strings.HasPrefix(line, "  next: ") || strings.HasPrefix(line, "  no next: ") {
				return line
			}
		}
		return ""
	}
	if got := nextOf(); got != "  no next: 1 open item has no place in the order of its work; pmo plan <id> --in <checkpoint> --first puts one first" {
		t.Errorf("no order: %q", got)
	}
	if got := p.pmoOK("summary", "--json", "--select", "scopes"); !strings.Contains(got, `"done":0,"unordered":1}`) {
		t.Errorf("no order, JSON: %s", got)
	}
	p.pmoOK("plan", "export", "--in", "prepare", "--first")
	if got := nextOf(); got != "  next: export  -  agreed  Export" {
		t.Errorf("an order: %q", got)
	}
	p.pmoOK("link", "format", "blocks", "export")
	if got := nextOf(); got != "  no next: 1 open item is blocked; pmo show <id> names what blocks it" {
		t.Errorf("blocked: %q", got)
	}
	got := p.pmoOK("summary", "--json", "--select", "scopes")
	wantAll(t, got, `"done":0`, `"blocked":1`, `"blocked_by":[{"id":"format"`)
	p.pmoInOK(`
add feature Import --id import --status agreed
plan import --in prepare
link format blocks import
`, "batch")
	if got := nextOf(); got != "  no next: 2 open items are blocked; pmo show <id> names what blocks it" {
		t.Errorf("two blocked: %q", got)
	}
	checkPausedWork(t, p, nextOf)
}

func checkPausedWork(t *testing.T, p *project, nextOf func() string) {
	t.Helper()
	p.pmoOK("set", "import", "status=on-hold")
	p.pmoOK("set", "export", "status=on-hold")
	paused := "  no next: 2 open items are on hold or halted; pmo set <id> status=<status> takes one up again"
	if got := nextOf(); got != paused {
		t.Errorf("on hold: %q", got)
	}
	if got := p.pmoOK("summary", "--json", "--select", "scopes"); !strings.Contains(got, `"paused":2}`) {
		t.Errorf("on hold, JSON: %s", got)
	}
	p.pmoInOK(`
add eval Speed --id speed --target fast
plan speed --in prepare
`, "batch")
	if got := nextOf(); got != "  no next: nothing open can be taken up, and 1 eval has not passed, which a run measures; pmo set <id> value=<value> result=<result> proof=<run> records one" {
		t.Errorf("an eval left: %q", got)
	}
	if got := p.pmoOK("summary", "--json", "--select", "scopes"); !strings.Contains(got, `"unmet":1}`) {
		t.Errorf("an eval left, JSON: %s", got)
	}
	p.pmoOK("set", "speed", "value=fast", "result=met", "proof=run1")
	if got := nextOf(); got != paused {
		t.Errorf("a met eval and work on hold: %q", got)
	}
}

func TestPlanFirstItemInEmptyCheckpointIsNext(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add checkpoint First --id c1
add feature Export --id export --status agreed
plan export --in c1
`, "batch")
	if got := p.pmoOK("summary"); !strings.Contains(got, "  next: export  -  agreed  Export\n") {
		t.Errorf("lone item in empty checkpoint not next:\n%s", got)
	}
	// Multiple items planned with no position into an empty checkpoint stay unordered.
	p.pmoInOK(`
add checkpoint Second --id c2
add feature One --id one --status agreed
add feature Two --id two --status agreed
plan one two --in c2
`, "batch")
	if got := p.pmoOK("show", "c2", "--select", "links"); strings.Contains(got, "step=") {
		t.Errorf("multiple items without position should stay unordered:\n%s", got)
	}
}
