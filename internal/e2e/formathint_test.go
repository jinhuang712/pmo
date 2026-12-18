package e2e

import (
	"strings"
	"testing"
)

// In a project that an earlier pmo made, whose store is of format 1, a required taskset says when it is linked, and
// again when its item is claimed, that its result is recorded on the link and that the store must be upgraded first,
// with what that asks of every clone; following the hint works. A store of format 2 gives the hint as before. pmo
// version names the format and the form of the store it finds in its JSON.
func TestATasksetResultSaysTheUpgradeItNeeds(t *testing.T) {
	t.Parallel()
	p := &project{t: t, dir: t.TempDir()}
	p.git("init", "-q")
	if err := writeLegacyStore(p.dir); err != nil {
		t.Fatal(err)
	}
	p.pmoOK("init")
	p.pmoOK("add", "checkpoint", "First", "--id", "first")
	p.pmoOK("add", "taskset", "Review", "--id", "review")
	const upgrade = "pmo upgrade first, after which every clone needs a pmo that reads format 2, packed"
	if r := p.pmo("link", "first", "must-pass", "review"); r.code != 0 || !strings.Contains(r.err, "the result of taskset review is recorded on this link, and the format of this store holds none: "+upgrade) {
		t.Errorf("link in format 1: %+v", r)
	}
	if r := p.pmo("--json", "version"); !strings.Contains(r.out, `"store":{"path":"project.pmo","format":1,"form":"text"}`) {
		t.Errorf("version in format 1:\n%s", r.out)
	}
	r := p.pmo("set", "first", "status=claimed")
	if r.code != 0 || !strings.Contains(r.err, "the format of this store holds no result on a link, so "+upgrade+"; then mark with pmo link first must-pass review result=met") {
		t.Errorf("claim in format 1: %+v", r)
	}
	p.pmoOK("upgrade")
	p.pmoOK("link", "first", "must-pass", "review", "result=met")
	if r := p.pmo("--json", "version"); !strings.Contains(r.out, `"store":{"path":"project.pmo","format":2,"form":"packed"}`) {
		t.Errorf("version in format 2:\n%s", r.out)
	}
	p.pmoOK("add", "taskset", "Docs", "--id", "docs")
	if r := p.pmo("link", "first", "must-pass", "docs"); r.code != 0 || strings.Contains(r.err, "upgrade") {
		t.Errorf("link in format 2: %+v", r)
	}
}

// The first edit in a new project can record a result for just one of two targets.
func TestANewProjectRecordsAResultForEachTargetWithoutAnUpgrade(t *testing.T) {
	skipIfPacked(t, "init creates its own project with the default format")
	t.Parallel()
	p := &project{t: t, dir: t.TempDir()}
	p.pmoOK("init")
	p.pmoInOK(`add checkpoint First
add checkpoint Second
add taskset Review
link first must-pass review result=met
link second must-pass review
`, "batch")
	p.pmoOK("check", "first")
	if r := p.pmo("check", "second"); r.code != 4 || !strings.Contains(r.out, "taskset  review") {
		t.Errorf("second checkpoint inherited a result: %+v", r)
	}
}
