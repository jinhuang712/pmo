package e2e

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// goalsProject has an objective with two evals, a taskset that one of them runs on, and a checkpoint that names both.
func goalsProject(t *testing.T) *project {
	t.Helper()
	p := roadProject(t)
	p.pmoInOK(`
add objective "A change is cheap" --id cheap-change
add eval "Speed" --id speed --in cheap-change --class threshold --target "50 ms" --value "98 ms" --result missed --proof "bench on 2026-12-03"
add eval "Diff size" --id diff-size --in cheap-change --class measure --value "17 lines"
add taskset "Public brief" --id public-brief --summary "1 draft and 8 changes"
link public-brief serves speed
add checkpoint "Fast" --id fast
link fast must-pass speed
link fast watches diff-size
`, "batch")
	return p
}

func TestAnEvalSaysItsTargetItsValueAndItsResult(t *testing.T) {
	t.Parallel()
	p := goalsProject(t)
	shown := p.pmoOK("show", "speed")
	for _, want := range []string{"target:   50 ms\n", "value:    98 ms\n", "result:   ❌ missed\n", "class:    threshold\n", "runs-on  public-brief", "must-pass-for  fast"} {
		if !strings.Contains(shown, want) {
			t.Errorf("show lacks %q:\n%s", want, shown)
		}
	}
	if out := p.pmoOK("render"); strings.Contains(out, "GOALS.md") {
		t.Errorf("the goals are a doc of the plan, and render wrote it:\n%s", out)
	}
	if sum := p.pmoOK("summary"); !strings.Contains(sum, "eval: 1 missed · 1 recorded") {
		t.Errorf("the summary does not count the evals:\n%s", sum)
	}
}

func TestANewValueDropsTheOldResult(t *testing.T) {
	t.Parallel()
	p := goalsProject(t)
	p.pmoOK("set", "speed", "value=41 ms")
	if shown := p.pmoOK("show", "speed"); !strings.Contains(shown, "result:   📊 none") || strings.Contains(shown, "proof:") {
		t.Errorf("the old result or its proof outlived its value:\n%s", shown)
	}
	p.pmoOK("set", "speed", "value=40 ms", "result=met", "proof=bench on 2026-12-08")
	if shown := p.pmoOK("show", "speed"); !strings.Contains(shown, "result:   ✅ met") || !strings.Contains(shown, "proof:    bench on 2026-12-08") {
		t.Errorf("a result given with its value was lost:\n%s", shown)
	}
	p.pmoOK("set", "speed", "target=30 ms")
	if shown := p.pmoOK("show", "speed"); !strings.Contains(shown, "result:   📊 none") || !strings.Contains(shown, "proof:") {
		t.Errorf("a new target must drop the result and keep the run:\n%s", shown)
	}
}

func TestACheckpointWaitsForTheEvalsThatMustPass(t *testing.T) {
	t.Parallel()
	p := goalsProject(t)
	const reminder = "verified while an eval that must pass has not (1): fast"
	p.pmoOK("set", "fast", "status=verified")
	if out := p.pmo("check").err; !strings.Contains(out, reminder) {
		t.Errorf("check does not remind of the missed eval:\n%s", out)
	}
	p.pmoOK("set", "speed", "value=40 ms", "result=met", "proof=bench")
	if out := p.pmo("check").err; strings.Contains(out, reminder) {
		t.Errorf("check still reminds of an eval that passed:\n%s", out)
	}
}

func TestDashboardShowsTheGoalsAndTheTaskSets(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := goalsProject(t)
	p.pmoOK("dashboard")
	page := filepath.Join(p.dir, "pmo.html")
	for hash, c := range map[string]struct{ wants, not []string }{
		// a goal is a definition that many checkpoints share, so the panel says what it asks for and never whether it is met
		"panel=goals": {
			[]string{`<p class="contents-label">Types</p>`, `title="Group by objective"`, `<span class="row-note">50 ms</span>`},
			[]string{`class="meter"`, `data-sym="s-`, `class="ring"`, "98 ms", "17 lines", "missed", "Group by result", ">Public brief<", ">A change is cheap<"},
		},
		"panel=goals&group=objective": {[]string{`<p class="contents-label">Objectives</p>`, `data-id="cheap-change">A change is cheap</a>`, `data-sym="t-threshold"`}, []string{`data-sym="s-`, `data-sym="ring"`, "98 ms"}},
		"panel=goals&view=tasksets":   {[]string{`data-id="public-brief">Public brief</a>`, `data-sym="t-threshold"`}, []string{`title="Group by`, `data-sym="s-`, "98 ms"}},
		"id=fast":                     {[]string{`class="row on-trunk is-check"`, `<span class="gate-cue">watched</span>`}, []string{"eval must pass", "eval watched"}},
		"id=speed":                    {[]string{`<dt class="fact-name">Target</dt><dd class="fact-value">50 ms</dd>`, "must pass for"}, nil},
	} {
		t.Run(hash, func(t *testing.T) {
			t.Parallel()
			dom := dumpDOM(t, page, hash)
			for _, want := range c.wants {
				if !strings.Contains(dom, want) {
					t.Errorf("#%s lacks %q", hash, want)
				}
			}
			_, list, _ := strings.Cut(dom, `class="with-contents"`)
			list, _, _ = strings.Cut(list, `id="side"`)
			for _, not := range c.not {
				if strings.Contains(list, not) {
					t.Errorf("#%s says %q in the list", hash, not)
				}
			}
		})
	}
}

// The same checks stand under many checkpoints, so each is a quiet row with its name and has no box: after the work that
// is open, what has not passed first, and before the work that is done.
func TestARoadNamesEveryCheckInAQuietRow(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoOK("upgrade")
	p.pmoInOK(`
add eval "Answers fast" --id fast-enough --class threshold --target "50 ms"
add eval "Reads well" --id reads-well --class verdict
add eval "Stays small" --id stays-small --class measure
add taskset "Read the docs" --id read-docs --on checkpoint
add checkpoint "First" --id first --status building
add feature "Done work" --id done-work --status verified --proof TestOne
add feature "Open work" --id open-work --status agreed
add checkpoint "Second" --id second --status agreed
link first delivers done-work
link first delivers open-work
link first must-pass fast-enough
link first must-pass reads-well
link first watches stays-small
link second must-pass fast-enough
set fast-enough value="40 ms" result=met proof=bench
`, "batch")
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "panel=roadmap")
	_, road, _ := strings.Cut(dom, `<div class="road">`)
	road, _, _ = strings.Cut(road, `class="road road-behind"`)
	var got []string
	for _, m := range regexp.MustCompile(`class="(row[^"]*)"[^>]* data-id="([^"]+)"`).FindAllStringSubmatch(road, -1) {
		name := m[2]
		if strings.Contains(m[1], "is-check") {
			name += "*"
		}
		got = append(got, name)
	}
	want := "first open-work reads-well* read-docs* fast-enough* stays-small* done-work second read-docs* fast-enough*"
	if s := strings.Join(got, " "); s != want {
		t.Errorf("the rows of the road are %q, want %q", s, want)
	}
	if strings.Contains(road, `class="block"`) {
		t.Error("the checks of a checkpoint must have no box")
	}
}

// The evals stand in the groups that the address names, in the order of the plan. What an eval came to orders nothing here.
func TestDashboardGroupsTheEvals(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := goalsProject(t)
	p.pmoInOK(`
add eval "Fast start" --id fast-start --class threshold --target "1 s" --value "0.4 s" --result met --proof bench
add eval "People agree" --id people-agree --class verdict --target "the owner says yes"
`, "batch")
	p.pmoOK("dashboard")
	page := filepath.Join(p.dir, "pmo.html")
	for hash, want := range map[string]string{
		"panel=goals":              "Verdict: | People agree | Threshold: | Speed | Fast start | Measure: | Diff size",
		"panel=goals&group=result": "Verdict: | People agree | Threshold: | Speed | Fast start | Measure: | Diff size",
		"panel=goals&group=none":   "Speed | Diff size | Fast start | People agree",
	} {
		t.Run(hash, func(t *testing.T) {
			t.Parallel()
			if got := issueOrder(dumpDOM(t, page, hash)); got != want {
				t.Errorf("#%s\n got %s\nwant %s", hash, got, want)
			}
		})
	}
}

// Where every eval has the same type, the type groups nothing, so the objectives do.
func TestEvalsOfOneTypeStandUnderTheirObjectives(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := goalsProject(t)
	p.pmoOK("set", "diff-size", "class=threshold")
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "panel=goals")
	if !strings.Contains(dom, `<p class="contents-label">Objectives</p>`) || strings.Contains(dom, `title="Group by type"`) {
		t.Error("a type that every eval shares still groups them")
	}
}

func TestASectionBecomesAnItemOnTheMove(t *testing.T) {
	t.Parallel()
	p := goalsProject(t)
	p.pmoInOK(`
add doc "Plan" --id plan --path plan.md
add section "Stability" --id stability --in plan
add section "Rename" --id rename-it --in plan
move stability --in cheap-change --kind eval
move rename-it --root --kind feature
`, "batch")
	wantLines(t, p.pmoOK("list", "--kind", "eval"), "stability  -  -  -  eval  Stability")
	if row := p.pmoOK("list", "--kind", "feature"); !strings.Contains(row, "  idea  -  feature  Rename") {
		t.Errorf("a section that became a feature has no first status:\n%s", row)
	}
	if r := p.pmo("move", "speed", "--in", "plan", "--kind", "feature"); r.code == 0 {
		t.Error("a feature was let under a doc")
	}
}

func TestOnlyAnEvalHasAResult(t *testing.T) {
	t.Parallel()
	p := goalsProject(t)
	for _, c := range []struct{ args, want string }{
		{"set fast result=met", "kind checkpoint takes no result"},
		{"set speed result=fine", "is not one of: met, missed"},
		{"set speed class=magical", "is not one of: verdict, benchmark"},
		{"set cheap-change class=verdict", "kind objective takes no class"},
		{"link public-brief serves fast", "serves links may end only at: eval"},
	} {
		if r := p.pmo(strings.Fields(c.args)...); r.code == 0 || !strings.Contains(r.err, c.want) {
			t.Errorf("%s: want a refusal with %q, got %d %s", c.args, c.want, r.code, r.err)
		}
	}
}
