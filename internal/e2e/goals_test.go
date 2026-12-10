package e2e

import (
	"path/filepath"
	"strings"
	"testing"
)

// goalsProject has an objective with two evals, a task set that one of them runs on, and a checkpoint that names both.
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
	for hash, wants := range map[string][]string{
		"panel=goals":               {`aria-label="Of 2 evals, 0 are met and 1 is missed."`, `<span class="goal-value">98 ms</span>`, `<span class="goal-target">50 ms</span>`, `<span class="goal-name fades">Public brief</span>`},
		"panel=goals&view=tasksets": {`data-id="public-brief">Public brief</a>`, `<span class="goal-name fades">A change is cheap</span>`},
		"id=fast":                   {"1 eval must pass", "1 eval watched"},
		"id=speed":                  {`<dt class="fact-name">Target</dt><dd class="fact-value">50 ms</dd>`, "must pass for"},
	} {
		t.Run(hash, func(t *testing.T) {
			t.Parallel()
			dom := dumpDOM(t, page, hash)
			for _, want := range wants {
				if !strings.Contains(dom, want) {
					t.Errorf("#%s lacks %q", hash, want)
				}
			}
		})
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
