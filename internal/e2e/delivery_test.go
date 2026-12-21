package e2e

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

func deliveryCheck(t *testing.T, p *project, id string, code int) engine.Readiness {
	t.Helper()
	r := p.pmo("check", id, "--delivery", "--json")
	var got engine.Readiness
	if err := json.Unmarshal([]byte(r.out), &got); err != nil || got.Delivery == nil || got.ID != id || r.code != code || got.Delivery.Ready != (code == 0) {
		t.Fatalf("%s delivery, want exit %d: %v %+v", id, code, err, r)
	}
	return got
}

func deliveryItem(t *testing.T, r engine.Readiness, id string) engine.DeliveryItem {
	t.Helper()
	for _, item := range r.Delivery.Items {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("no %s in %+v", id, r.Delivery)
	return engine.DeliveryItem{}
}

const releaseSetup = `
add checkpoint "Prepare" --id prepare --status verified --proof "First preparation"
add checkpoint "Review" --id review --status verified --proof "Independent review"
add checkpoint "Publish" --id publish --status building
link publish waits-for prepare
add release "Edition" --id edition
link edition ships review
link edition ships publish
`

func TestDeliveryAfterUpstreamMerge(t *testing.T) {
	t.Parallel()
	p, accepted := mergeWithReopenedPrerequisite(t)
	if got := p.pmoOK("check", "edition"); got != "edition  ready\n" {
		t.Fatal(got)
	}
	r := deliveryCheck(t, p, "edition", 4)
	if !r.Ready || len(r.Delivery.Items) != 4 {
		t.Fatalf("direct or scope %+v", r)
	}
	root := deliveryItem(t, r, "edition")
	if root.Status != "verified" || root.AcceptedAt != accepted || root.Proof != "Published receipt" || len(root.Conditions) != 2 {
		t.Fatalf("original receipt or shipment changed: %+v", root)
	}
	up := deliveryItem(t, r, "prepare")
	if strings.Join(up.Path, " ") != "edition ships publish waits-for prepare" || up.Status != "building" {
		t.Fatalf("wrong prerequisite: %+v", up)
	}
	line := p.pmo("check", "edition", "--delivery")
	if line.code != 4 {
		t.Fatalf("%+v", line)
	}
	wantAll(t, line.out, "direct ready  delivery needs attention", "gap  edition ships publish waits-for prepare", "Published receipt")
	// The author date runs backwards. Only the upstream item is rechecked.
	p.pmoOK("set", "prepare", "status=verified", "proof=New preparation")
	p.commitAt(day(2))
	r = deliveryCheck(t, p, "edition", 4)
	pub := deliveryItem(t, r, "publish")
	if !r.Ready || pub.AcceptedAt != accepted || len(pub.Conditions) != 1 || !pub.Conditions[0].Passed || pub.Conditions[0].Review == "" || pub.Conditions[0].Failed {
		t.Fatalf("rechecked only the upstream item: %+v", pub)
	}
	line = p.pmo("check", "edition", "--delivery", "--full")
	wantAll(t, line.out, "review  edition ships publish waits-for prepare", "New preparation", "Original rehearsal", "Published receipt")
	if strings.Contains(line.out, "failed") || strings.Contains(line.out, "edition ships prepare") {
		t.Fatal(line.out)
	}
	deliveryCheck(t, p, "review", 0)
	if out := p.git("status", "--porcelain"); out != "" {
		t.Fatalf("read modified the plan: %s", out)
	}
}

func mergeWithReopenedPrerequisite(t *testing.T) (*project, string) {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(releaseSetup, "batch")
	p.commitAt(day(1))
	main := strings.TrimSpace(p.git("branch", "--show-current"))
	p.git("checkout", "-qb", "accepted")
	p.pmoInOK(`
set publish status=verified proof="Original rehearsal"
set edition status=verified proof="Published receipt"
`, "batch")
	p.commitAt(day(4))
	accepted := strings.TrimSpace(p.git("rev-parse", "HEAD"))
	deliveryCheck(t, p, "edition", 0)
	p.git("checkout", "-q", main)
	p.pmoOK("set", "prepare", "status=building", "note=Reopened")
	p.commitAt(day(3))
	p.git("merge", "-q", "--no-edit", "accepted")
	return p, accepted
}

func TestDeliveryConditionsAndObservations(t *testing.T) {
	skipIfPacked(t, "uses per-target results on a packed project directly")
	t.Parallel()
	p := deliveryWithGaps(t)
	wantAll(t, p.pmoOK("check", "review", "edition"), "review  ready\n", "edition  ready\n", "reference")
	resolveDeliveryGaps(t, p)
	short := p.pmoOK("check", "edition", "--delivery")
	wantAll(t, short, "direct ready  delivery ready", "watches duration  Duration  missed", "subwork quote", "--full")
	if strings.Contains(short, "Slow run") || strings.Contains(short, "unrelated") {
		t.Fatal(short)
	}
	full := p.pmoOK("check", "edition", "--delivery", "--full")
	wantAll(t, full, "met  edition ships review delivers export-data eval quality", "[target quotes and accents]", "[proof Quote run]", "[must-pass+standing]", "Slow run", "four seconds")
	for _, exclude := range []string{"retired", "reference", "unrelated", "subwork separate", "blocked-by format-choice"} {
		if strings.Contains(full, exclude) {
			t.Fatalf("included %s: %s", exclude, full)
		}
	}
	// No inference from proof prose. A new criterion and a measured
	// failure each have a different effect, even with a saved pass.
	p.pmoOK("set", "quality", "target=quotes, accents and whitespace")
	got := deliveryItem(t, deliveryCheck(t, p, "edition", 4), "export-data")
	for _, c := range got.Conditions {
		if c.ID == "quality" && (c.Review == "" || c.Failed || c.Evidence.Accepted.Target != "quotes and accents") {
			t.Fatalf("changed criterion: %+v", c)
		}
	}
	p.pmoOK("set", "quality", "target=quotes and accents", "result=met", "value=quotes", "proof=Quote run")
	deliveryCheck(t, p, "edition", 0)
	p.pmoOK("set", "quality", "value=quotes and accents", "result=met", "proof=Second run")
	changedPass := p.pmoOK("check", "edition", "--delivery")
	wantAll(t, changedPass, "direct ready  delivery ready", "met  edition ships review delivers export-data eval quality", "measured again since acceptance")
	runs := "accepted: quotes (met) [proof Quote run]; now: quotes and accents (met) [proof Second run]"
	if strings.Contains(changedPass, runs) {
		t.Errorf("the short text must leave both runs to --full:\n%s", changedPass)
	}
	wantAll(t, p.pmoOK("check", "edition", "--delivery", "--full"), runs)
	p.pmoOK("set", "quality", "value=none", "result=missed", "proof=Failed run")
	line := p.pmo("check", "edition", "--delivery")
	if line.code != 4 {
		t.Fatal(line.out)
	}
	wantAll(t, line.out, "failed  edition ships review delivers export-data eval quality", "accepted: quotes (met)", "now: none (missed)")
}

func resolveDeliveryGaps(t *testing.T, p *project) {
	t.Helper()
	// Independently remove one unmet requirement at a time. The standing
	// result on review must never count as a run on export-data.
	for _, step := range []struct {
		change string
		gaps   []string
	}{
		{"", []string{"taskset", "blocked-by", "proof"}},
		{"set export-data proof=\"Quote review\"", []string{"taskset", "blocked-by"}},
		{"set format-choice status=verified proof=\"Decision recorded\"", []string{"taskset"}},
		{"link export-data must-pass inspect result=met", nil},
	} {
		if step.change != "" {
			p.pmoInOK(step.change+"\n", "batch")
		}
		code := 4
		if len(step.gaps) == 0 {
			code = 0
		}
		got := deliveryCheck(t, p, "edition", code)
		item := deliveryItem(t, got, "export-data")
		if !got.Ready || len(item.Observations) != 2 || item.Observations[0].ID != "duration" || item.Observations[0].Now.Result != "missed" || item.Observations[1].ID != "quote" {
			t.Fatalf("observations: %+v", item)
		}
		var gaps []string
		for _, c := range item.Conditions {
			if !c.Passed {
				gaps = append(gaps, c.Type)
			}
			if c.ID == "inspect" && (!c.Passed && (c.Source != "standing" || c.Why != "at-acceptance") || c.Passed && (c.Source != "must-pass+standing" || c.Result != "met")) {
				t.Fatalf("check source: %+v", c)
			}
		}
		if !slices.Equal(gaps, step.gaps) {
			t.Fatalf("after %q: gaps %v, want %v", step.change, gaps, step.gaps)
		}
	}
}

func deliveryWithGaps(t *testing.T) *project {
	t.Helper()
	p := newPackedProject(t)
	p.pmoInOK(releaseSetup+`
set publish status=verified proof="Original rehearsal"
set edition status=verified proof="Publication receipt"
add feature "Export" --id export-data --status verified
add issue "Format" --id format-choice --class discussion
link format-choice blocks export-data
add task "Quote titles" --id quote --in export-data --status on-hold
add task "Retired" --id retired --in export-data --status archived
add task "Separate" --id separate --in export-data
link prepare delivers separate
set separate status=verified proof="Separate run"
add decision "A reference" --id reference
link review delivers reference
link review delivers export-data
add taskset "Inspect" --id inspect --on feature
link review must-pass inspect result=met
add eval "Criterion" --id quality --target "quotes and accents" --value "quotes" --result met --proof "Quote run"
link export-data must-pass quality result=met
add eval "Duration" --id duration --class measure --value "four seconds" --result missed --proof "Slow run"
link export-data watches duration
link duration checks review
add issue "Unrelated" --id unrelated
link unrelated relates export-data
`, "batch")
	p.commitAt(day(1))
	return p
}

func TestDeliveryScopeAndLimits(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(releaseSetup+`
set publish status=verified proof="Rehearsal"
link review waits-for prepare
add milestone "Gate" --id gate
add feature "Export" --id export-data --status verified --proof "review record"
link prepare delivers export-data
`, "batch")
	p.commitAt(day(1))
	got := deliveryCheck(t, p, "edition", 0)
	if len(got.Delivery.Items) != 5 || len(deliveryItem(t, got, "review").Conditions) != 1 || len(deliveryItem(t, got, "publish").Conditions) != 1 {
		t.Fatalf("diamond lost an edge or duplicated work: %+v", got.Delivery)
	}
	wantAll(t, p.pmoOK("check", "gate", "--delivery", "--full"), "gate waits-for prepare", "(by place)")
	for _, args := range [][]string{{"--delivery"}, {"--full", "edition"}, {"--delivery", "--reminders", "edition"}} {
		if r := p.pmo(append([]string{"check"}, args...)...); r.code != 2 {
			t.Fatalf("bad scope: %+v", r)
		}
	}
	many := p.pmoOK("check", "edition", "prepare", "edition", "--delivery", "--json", "--select", "id,delivery")
	var selected []engine.Readiness
	if err := json.Unmarshal([]byte(many), &selected); err != nil || len(selected) != 2 || selected[0].ID != "edition" || selected[1].ID != "prepare" || selected[0].Delivery == nil || strings.Contains(many, `"gaps"`) {
		t.Fatal(many)
	}
	p.pmoOK("link", "prepare", "waits-for", "publish")
	line := p.pmo("check", "edition", "--delivery")
	if line.code != 4 {
		t.Fatal(line.out)
	}
	wantAll(t, line.out, "dependency cycle", "direct ready")
	p.pmoOK("unlink", "prepare", "waits-for", "publish")
	p.pmoOK("link", "publish", "delivers", "export-data")
	wantAll(t, p.pmo("check", "edition", "--delivery").out, "conflicting owners")
	p.git("restore", "--", "project.pmo")
	deliveryCheck(t, p, "edition", 0)
	// Restore only the data in a fresh directory, without its history.
	copyProject := &project{t: t, dir: t.TempDir()}
	copyProject.write("project.pmo", p.read("project.pmo"))
	copyProject.pmoOK("check", "edition")
	unavailable := deliveryItem(t, deliveryCheck(t, copyProject, "edition", 4), "publish")
	if unavailable.AcceptedAt != "" || !slices.Contains(unavailable.Limits, "acceptance history unavailable") {
		t.Fatalf("lost history: %+v", unavailable)
	}
}

func TestDeliverySummaryAndConflict(t *testing.T) {
	t.Parallel()
	m := newMergeFixture(t)
	m.pmoInOK(`
add checkpoint "Review" --id review --status verified
add taskset "Inspect" --id inspect --on checkpoint
set alpha status=verified
link review delivers alpha
`, "batch")
	m.commit("recorded")
	m.pmoOK("check")
	wantAll(t, m.pmoOK("summary"), "checkpoint: none open", "2 verified items with direct gaps today", "1 only in standing checks")
	wantAll(t, m.pmoOK("summary", "--json"), `"verified_with_gaps":2`, `"standing_only":1`)
	m.pmoOK("set", "alpha", "proof=review")
	m.pmoOK("set", "inspect", "on=")
	m.commit("evidence")
	if out := m.pmoOK("summary"); strings.Contains(out, "direct gaps") {
		t.Fatal(out)
	}
	deliveryCheck(t, m.project, "review", 0)
	m.stopped(func() { m.pmoOK("set", m.a, "title=Theirs") }, func() { m.pmoOK("set", m.a, "title=Ours") })
	m.mergeStops()
	m.pmoOK("check", "review")
	r := deliveryCheck(t, m.project, "review", 4)
	if !slices.Contains(r.Delivery.Items[0].Limits, "unresolved merge") {
		t.Fatalf("missing merge limit: %+v", r.Delivery)
	}
}

func TestCheckRemindsOfVerifiedItemWithOpenBlocker(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add feature "Ship feature" --id feat --status verified --proof "TestShip"
add bug "Open blocker" --id bug-open
add bug "Second blocker" --id bug-two
add bug "Closed blocker" --id bug-done --status verified --proof "TestDone"
add decision "Reference only" --id dec-ref
link bug-open blocks feat
link bug-two blocks feat
link bug-done blocks feat
link dec-ref blocks feat
`, "batch")
	r := p.pmo("check")
	if r.code != 0 || r.out != "" || !strings.Contains(r.err, "pmo: reminder: verified while a blocker is open (1): feat (bug-open, bug-two)") {
		t.Fatalf("check: code=%d out=%q err=%q", r.code, r.out, r.err)
	}
	rem := p.pmoOK("check", "--reminders")
	if !strings.Contains(rem, "verified while a blocker is open (1)\n  feat  Ship feature  (bug-open, bug-two)") {
		t.Errorf("check --reminders:\n%s", rem)
	}
	var listed []struct {
		Text   string              `json:"text"`
		IDs    []string            `json:"ids"`
		Others map[string][]string `json:"others"`
	}
	if err := json.Unmarshal([]byte(p.pmoOK("check", "--reminders", "--json")), &listed); err != nil {
		t.Fatalf("reminders json: %v", err)
	}
	found := false
	for _, entry := range listed {
		if entry.Text == "verified while a blocker is open" {
			found = slices.Equal(entry.IDs, []string{"feat"}) && slices.Equal(entry.Others["feat"], []string{"bug-open", "bug-two"})
		}
	}
	if !found {
		t.Errorf("reminders json missing exact blocked entry: %+v", listed)
	}
	p.pmoOK("set", "bug-open", "status=verified", "proof=TestFixed")
	p.pmoOK("set", "bug-two", "status=verified", "proof=TestFixed2")
	if after := p.pmo("check"); after.code != 0 || strings.Contains(after.err, "blocker is open") {
		t.Errorf("after closing blockers: code=%d err=%q", after.code, after.err)
	}
}

func TestDeliveryReusesProjectFacts(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(releaseSetup+`
add feature "Export" --id export-data --status verified --proof "Export run"
add task "Quote titles" --id quote --in export-data --status building
add issue "Format" --id format-choice --class discussion
link format-choice blocks export-data
link prepare delivers export-data
add feature "Export" --id other
link other relates export-data
`, "batch")
	p.commitAt(day(1))
	// Expected independently of the delivery walk: the release ships
	// two checkpoints. Only one waits for Prepare. The child is inherited
	// through Export and neither the child nor the blocker is a shipment.
	ships := p.pmoOK("list", "--from", "edition", "--follow", "ships", "--depth", "1", "--titles")
	if strings.Count(ships, "\n") != 2 || !strings.Contains(ships, "review  Review") || !strings.Contains(ships, "publish  Publish") {
		t.Fatal(ships)
	}
	checkDeliveryGroups(t, p)
	first := deliveryCheck(t, p, "edition", 4)
	work := deliveryItem(t, first, "export-data")
	if strings.Join(work.Path, " ") != "edition ships publish waits-for prepare delivers export-data" || len(work.Observations) != 1 || work.Observations[0].ID != "quote" || len(first.Delivery.Items) != 6 {
		t.Fatalf("wrong scope: %+v", first.Delivery)
	}
	if changed := p.git("status", "--porcelain"); changed != "" {
		t.Fatalf("grouping or check changed the plan: %s", changed)
	}
	p.pmoOK("set", "export-data", "title=Send files")
	renamed := deliveryItem(t, deliveryCheck(t, p, "edition", 4), "export-data")
	if renamed.Title != "Send files" || !slices.Equal(renamed.Path, work.Path) || renamed.AcceptedAt != work.AcceptedAt {
		t.Fatalf("identity lost: %+v", renamed)
	}
	p.pmoOK("set", "format-choice", "status=verified", "proof=Format agreed")
	next := deliveryCheck(t, p, "edition", 4)
	if len(next.Delivery.Items) != 5 || !deliveryItem(t, next, "export-data").Conditions[0].Clear() {
		t.Fatalf("resolved blocker held back work: %+v", next.Delivery)
	}
	wantAll(t, p.pmoOK("show", "export-data"), "blocked-by", "format-choice", "waits on: none")
	if got := p.pmoOK("list", "--from", "edition", "--follow", "ships", "--depth", "1", "--titles"); got != ships {
		t.Fatal(got)
	}
	p.pmoOK("plan", "quote", "--in", "review")
	placed := deliveryCheck(t, p, "edition", 4)
	if len(deliveryItem(t, placed, "export-data").Observations) != 0 || strings.Join(deliveryItem(t, placed, "quote").Path, " ") != "edition ships review delivers quote" {
		t.Fatalf("placement did not override inherited work: %+v", placed.Delivery)
	}
}

func checkDeliveryGroups(t *testing.T, p *project) {
	t.Helper()
	owned := []string{"list", "--from", "prepare", "--follow", "owns", "--depth", "1"}
	all := p.pmoOK(append(owned, "--titles")...)
	wantAll(t, all, "export-data  Export", "quote  Quote titles")
	for _, key := range []string{"kind", "status"} {
		grouped := p.pmoOK(append(owned, "--by", key, "--titles")...)
		wantAll(t, grouped, "export-data", "quote")
		if strings.Contains(grouped, "format-choice") || strings.Contains(grouped, "other  Export") {
			t.Fatal(grouped)
		}
	}
	if limited := p.pmoOK(append(owned, "--limit", "1", "--titles")...); !strings.HasPrefix(all, limited) || strings.Count(limited, "\n") != 1 {
		t.Fatal(limited)
	}
}

func TestDeliveryMissingProofReference(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "Cut" --id cut
add feature "Export" --id export-data --status verified --proof "see record.md"
link cut delivers export-data
`, "batch")
	p.write("record.md", "reviewed")
	p.writeEvidence("folder.js/sample.md")
	p.pmoOK("add", "task", "Another check", "--id", "another", "--status", "verified", "--proof", "folder.js")
	p.commitAt(day(1))
	p.expectMissing(nil)
	wantAll(t, p.pmoOK("show", "export-data", "--select", "evidence"), "evidence=proof")
	deliveryCheck(t, p, "cut", 0)
	p.git("rm", "-q", "record.md")
	p.commitAt(day(2))
	p.pmoOK("check", "cut")
	lost := deliveryItem(t, deliveryCheck(t, p, "cut", 4), "export-data")
	if len(lost.Limits) != 1 || !strings.Contains(lost.Limits[0], "record.md") {
		t.Fatalf("missing reference: %+v", lost)
	}
	missing := map[string][]string{"export-data": {"record.md"}}
	p.expectMissing(missing)
	p.writeEvidence("record.md/child.md")
	p.expectMissing(missing)
	deliveryCheck(t, p, "cut", 4)
	wantAll(t, p.pmoOK("show", "export-data", "--select", "evidence"), "evidence=-")
	p.remove("record.md/child.md")
	p.remove("record.md")
	p.git("restore", "--source=HEAD~1", "--", "record.md")
	p.expectMissing(nil)
	deliveryCheck(t, p, "cut", 0)
	p.write("sample_test.go", "package sample\nimport \"testing\"\nfunc TestSample(t *testing.T) {}\n")
	p.pmoInOK(`
add checkpoint "Shallow" --id shallow-cp
add task "Bare prose" --id bare-prose --status verified --proof "TestSample; owner checked pmo.html and FORMAT.md"
add task "Dir proof" --id dir-proof --status verified --proof "folder.js"
link shallow-cp delivers bare-prose
link shallow-cp delivers dir-proof
`, "batch")
	p.commitAt(day(3))
	shallow := &project{t: t, dir: t.TempDir()}
	p.git("clone", "-q", "--depth=2", "file://"+p.dir, shallow.dir)
	shallow.expectMissing(nil)
	wantAll(t, shallow.pmoOK("show", "bare-prose", "--select", "evidence"), "evidence=proof")
	deliveryCheck(t, shallow, "shallow-cp", 0)
}
