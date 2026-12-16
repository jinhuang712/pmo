package e2e

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// viewsSetup makes a store with two modules, features at every stage, checkpoints that deliver, issues, a bug,
// a task and a doc in Chinese: a project that every view has something to say about.
const viewsSetup = `add module "App" --path docs/app
add module "Lib" --path docs/lib
add feature "Push back" --in app --priority P0 --class must-have --effort S --status building --tag ux --summary "the agent says what does not fit"
add feature "Keep the context" --in app --priority P1 --class magical --effort M --status agreed
add feature "Merge docs" --in app --class magical --effort S --status idea --body @merge.md
add feature "Old thing" --in app --class must-have --effort L --status verified
add feature "Lib feature" --in lib --priority P1 --class good-to-have --effort XL --status specced
add feature "Unrated" --status idea
add checkpoint "First checkpoint" --in app --status verified
add checkpoint "Second checkpoint" --in app --status building
link second-checkpoint delivers push-back
link second-checkpoint delivers old-thing
link second-checkpoint delivers merge-docs
add issue "It is slow" --in app --priority P0 --status idea
add bug "It crashes" --priority P1 --status building
add task "Write tests" --status agreed --priority P2
add checkpoint "Lib road" --in lib --status verified
add doc "Notes 文档" --path docs/notes.md --body @notes.md
`

func viewsProject(t *testing.T) *project {
	p := newProject(t)
	p.write("merge.md", "The merge of two branches is clean when the changes touch different fields. Merging docs never fails.\n\nSee git merge.\n")
	p.write("notes.md", "这是一个关于合并的测试文档，包含中文内容。\n")
	p.pmoInOK(viewsSetup, "batch")
	return p
}

// TestTheItemsByStageAreAList pins the list that replaces the board: the open items by status, each stage by priority
// and then in tree order, split by a second key, and with the closed stages when --open is left out.
func TestTheItemsByStageAreAList(t *testing.T) {
	t.Parallel()
	p := viewsProject(t)
	stages := []string{"list", "--open", "--by", "status", "--sort", "priority", "--no-ids"}
	want := "status: idea (3)\n  idea  P0  issue  It is slow\n  idea  -  feature  Merge docs\n  idea  -  feature  Unrated\n" +
		"status: agreed (2)\n  agreed  P1  feature  Keep the context\n  agreed  P2  task  Write tests\n" +
		"status: specced (1)\n  specced  P1  feature  Lib feature\n" +
		"status: building (3)\n  building  P0  feature  Push back\n  building  P1  bug  It crashes\n  building  -  checkpoint  Second checkpoint\n"
	if got := p.pmoOK(stages...); got != want {
		t.Errorf("by stage:\n%s\nwant:\n%s", got, want)
	}
	if got, want := p.pmoOK("list", "feature", "--by", "status,class", "--no-ids"), "          magical           must-have  good-to-have  normal\n"+
		"--------  ----------------  ---------  ------------  -------\n"+
		"idea      Merge docs        ·          ·             Unrated\n"+
		"agreed    Keep the context  ·          ·             ·\n"+
		"specced   ·                 ·          Lib feature   ·\n"+
		"building  ·                 Push back  ·             ·\n"+
		"verified  ·                 Old thing  ·             ·\n"; got != want {
		t.Errorf("features by stage and class:\n%s\nwant:\n%s", got, want)
	}
}

// TestTheBoardIsGone pins the usage error of the board, which names the list of the items by stage.
func TestTheBoardIsGone(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	for _, args := range [][]string{{"board"}, {"board", "task", "--by", "priority", "--all"}, {"help", "board"}} {
		r := p.pmo(args...)
		if want := "pmo: board is no longer a command; the items by stage are pmo list --open --by status --sort priority, each stage split by a field is --by status,<field>, and with the closed stages too it is the list without --open\n"; r.code != 2 || r.err != want {
			t.Errorf("%v: exit %d, stderr %q", args, r.code, r.err)
		}
	}
}

func TestSummary(t *testing.T) {
	t.Parallel()
	p := viewsProject(t)
	// the line of the project counts what needs attention, the unplanned and the uncovered of the whole project and says
	// so, since its other lines count the items under no module alone; a module's line counts those of the module, each
	// as the command it names lists them
	want := filepath.Base(p.dir) + "\n  checkpoint: no checkpoints of its own; 3 in 2 modules, 1 open\n  road: 1 building at once: app 1; in the order of their waits: pmo list checkpoint --open --by road_depth --select module\n  attention in the whole project: 2 building (run " + buildList + ")\n  feature: 1 idea\n  bug: 1 building\n  task: 1 agreed\n  unplanned in the whole project: 6 open (run pmo list --open --schedulable true --owner :none)\n  missing in the whole project: 1 feature without effort · 2 without priority · 1 issue without class · 7 untagged\n  uncovered in the whole project: 2 must-have features (run pmo list feature --class must-have --away false --evidence :none)\n  open P0/P1:\n    it-crashes  P1  building  It crashes\n\n" +
		"App [app]\n  checkpoint: 🟨 2 Second checkpoint [second-checkpoint] — implementation, 1 of 3 delivered items verified\n" +
		"  no next: 2 open items have no place in the order of its work; pmo plan <id> --in <checkpoint> --first puts one first\n" +
		"  evidence: 1 verified item with direct gaps today\n" +
		"  attention: 1 building (run " + buildList + " --in app)\n  feature: 1 idea · 1 agreed · 1 building · 1 verified\n  checkpoint: 1 building · 1 verified\n  issue: 1 idea\n  unplanned: 2 open (run pmo list --open --schedulable true --owner :none --in app)\n  missing: 1 without priority · 1 issue without class · 3 untagged\n  uncovered: 2 must-have features (run pmo list feature --class must-have --away false --evidence :none --in app)\n  open P0/P1:\n" +
		"    push-back  P0  building  Push back\n    it-is-slow  P0  idea  It is slow\n    keep-the-context  P1  agreed  Keep the context\n\n" +
		"Lib [lib]\n  checkpoint: none open\n  feature: 1 specced\n  checkpoint: 1 verified\n  unplanned: 1 open (run pmo list --open --schedulable true --owner :none --in lib)\n  missing: 1 untagged\n  open P0/P1:\n    lib-feature  P1  specced  Lib feature\n"
	if got := p.pmoOK("summary"); got != want {
		t.Errorf("summary:\n%s\nwant:\n%s", got, want)
	}
	wantMissingCountsAreTheRowsOfTheirLists(t, p, want)
	_, lib, _ := strings.Cut(want, "\n\nLib [")
	if got := p.pmoOK("summary", "--in", "lib"); got != "Lib ["+lib {
		t.Errorf("summary --in lib:\n%s", got)
	}
	var s struct {
		Scopes []struct {
			Name       string
			Module     string
			State      string
			Checkpoint *struct{ Delivered, Done int }
			Kinds      []struct{ Kind string }
			Missing    *struct{ Effort, Priority, Class, Tags int }
			Open       []struct{ ID string }
			Whole      []string `json:"whole_project"`
		}
	}
	if err := json.Unmarshal([]byte(p.pmoOK("summary", "--json")), &s); err != nil || len(s.Scopes) != 3 {
		t.Fatalf("summary --json: %v %+v", err, s)
	}
	if app := s.Scopes[1]; app.Module != "app" || app.State != "open" || app.Checkpoint == nil || app.Checkpoint.Delivered != 3 || app.Checkpoint.Done != 1 || len(app.Open) != 3 {
		t.Errorf("app: %+v", app)
	}
	// the scope of the project names the keys that count the whole project, and a module's names none
	if root, app := s.Scopes[0].Whole, s.Scopes[1].Whole; strings.Join(root, ",") != "attention,unplanned,missing,uncovered" || app != nil {
		t.Errorf("whole_project: the project %v, app %v", root, app)
	}
	if appM := s.Scopes[1].Missing; appM == nil || appM.Effort != 0 || appM.Priority != 1 || appM.Class != 1 || appM.Tags != 3 {
		t.Errorf("app missing: %+v", appM)
	}
	if r := p.pmo("summary", "--in", "push-back"); r.code != 1 || !strings.Contains(r.err, "a module") {
		t.Errorf("--in a feature: exit %d %q", r.code, r.err)
	}
	// a module with nothing in it is not printed
	p.add("module", "Empty", "--path", "docs/empty")
	if got := p.pmoOK("summary"); strings.Contains(got, "Empty") {
		t.Errorf("an empty module:\n%s", got)
	}
}

var (
	blockHead   = regexp.MustCompile(`(?m)^\S.*$`)
	moduleHead  = regexp.MustCompile(`\[([^\]]+)\]$`)
	missingLine = regexp.MustCompile(`(?m)^  missing(?: in the whole project)?: (.*)$`)
	missingPart = regexp.MustCompile(`^(\d+) (features? without effort|without priority|issues? without class|untagged)$`)
	// missingLists are the lists that count each part of the missing line, after pmo.
	missingLists = map[string][]string{
		"feature without effort": {"list", "feature", "--missing", "effort", "--count"},
		"without priority":       {"list", "--missing", "priority", "--count"},
		"issue without class":    {"list", "issue", "--missing", "class", "--count"},
		"untagged":               {"list", "--missing", "tags", "--count"},
	}
)

// wantMissingCountsAreTheRowsOfTheirLists wants each count of every missing line of a summary to be the count of its
// list, scoped as the line is: the whole project for the line of the project, and --in <module> for a module's.
func wantMissingCountsAreTheRowsOfTheirLists(t *testing.T, p *project, summary string) {
	t.Helper()
	seen := 0
	for block := range strings.SplitSeq(summary, "\n\n") {
		var in []string
		if m := moduleHead.FindStringSubmatch(blockHead.FindString(block)); m != nil {
			in = []string{"--in", m[1]}
		}
		line := missingLine.FindStringSubmatch(block)
		if line == nil {
			continue
		}
		for part := range strings.SplitSeq(line[1], " · ") {
			m := missingPart.FindStringSubmatch(part)
			if m == nil {
				t.Fatalf("a part of the missing line that no list counts: %q", part)
			}
			key := strings.NewReplacer("features", "feature", "issues", "issue").Replace(m[2])
			args := append(slices.Clone(missingLists[key]), in...)
			if got := strings.TrimSpace(p.pmoOK(args...)); got != m[1] {
				t.Errorf("pmo %s: %s, and the line %q counts %s", strings.Join(args, " "), got, line[0], m[1])
			}
			seen++
		}
	}
	if seen == 0 {
		t.Fatalf("no missing line:\n%s", summary)
	}
}

// TestAProjectWithoutModulesMarksNoCountAsWhole wants no whole_project in the JSON of a project without modules, whose
// one scope counts only itself, as its text says no "in the whole project".
func TestAProjectWithoutModulesMarksNoCountAsWhole(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "Loose", "--status", "building")
	if got := p.pmoOK("summary", "--json"); strings.Contains(got, "whole_project") || !strings.Contains(got, `"attention":{"building":1}`) {
		t.Errorf("summary --json:\n%s", got)
	}
}

// matrixList is the read that replaces the matrix: the open features that a checkpoint plans, by class and effort.
var matrixList = []string{"list", "feature", "--open", "--schedulable", "true", "--by", "class,effort"}

func TestTheGridOfOpenFeaturesByClassAndEffort(t *testing.T) {
	t.Parallel()
	p := viewsProject(t)
	// a feature with no class stands in the row of normal, which it counts as; one with no effort in the last column,
	// -, and a value no feature has makes none
	want := "              S           M                 XL           -\n" +
		"------------  ----------  ----------------  -----------  -------\n" +
		"magical       merge-docs  keep-the-context  ·            ·\n" +
		"must-have     push-back   ·                 ·            ·\n" +
		"good-to-have  ·           ·                 lib-feature  ·\n" +
		"normal        ·           ·                 ·            unrated\n"
	if got := p.pmoOK(matrixList...); got != want {
		t.Errorf("grid:\n%s\nwant:\n%s", got, want)
	}
	if got := p.pmoOK(append(matrixList, "--in", "app")...); strings.Contains(got, "lib-feature") || !strings.Contains(got, "keep-the-context") {
		t.Errorf("grid --in app:\n%s", got)
	}
	if got, want := p.pmoOK(append(matrixList, "--count")...), "              S  M  XL  -\n"+
		"------------  -  -  --  -\n"+
		"magical       1  1  ·   ·\n"+
		"must-have     1  ·  ·   ·\n"+
		"good-to-have  ·  ·  1   ·\n"+
		"normal        ·  ·  ·   1\n"; got != want {
		t.Errorf("grid --count:\n%s\nwant:\n%s", got, want)
	}
}

// TestTheMatrixIsGone pins the usage error of the matrix, which names the list that draws the same grid.
func TestTheMatrixIsGone(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	for _, args := range [][]string{{"matrix"}, {"matrix", "--in", "app"}, {"help", "matrix"}} {
		r := p.pmo(args...)
		if want := "pmo: matrix is no longer a command; the open features by class and effort are pmo list feature --open --schedulable true --by class,effort\n"; r.code != 2 || r.err != want {
			t.Errorf("%v: exit %d, stderr %q", args, r.code, r.err)
		}
	}
}

func TestTheGridAndSummaryExcludeParentFeatureGroups(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add module "App" --id app --path docs/app
add feature "Elements" --id elements --in app
add feature "Line" --id line-feat --in elements --effort S --priority P1 --tag ui
add feature "Box" --id box-feat --in elements --effort M --priority P2 --tag ui
add feature "Done group" --id done-feat --in app --status verified --proof TestDone
`, "batch")
	want := "        S          M\n" +
		"------  ---------  --------\n" +
		"normal  line-feat  box-feat\n"
	if got := p.pmoOK(matrixList...); got != want {
		t.Errorf("the grid included a parent group:\n%s\nwant:\n%s", got, want)
	}
	if sub := p.pmoOK(append(matrixList, "--in", "elements")...); sub != want {
		t.Errorf("the grid --in elements:\n%s\nwant:\n%s", sub, want)
	}
	if sum := p.pmoOK("summary"); strings.Contains(sum, "missing:") {
		t.Errorf("summary counted parent group or closed item as missing metadata:\n%s", sum)
	}
	var sumJSON struct {
		Scopes []struct {
			Missing any `json:"missing"`
		}
	}
	if err := json.Unmarshal([]byte(p.pmoOK("summary", "--json")), &sumJSON); err != nil || len(sumJSON.Scopes) != 1 || sumJSON.Scopes[0].Missing != nil {
		t.Errorf("summary --json missing should be omitted: err=%v %+v", err, sumJSON)
	}
}

func TestTheGridWrapsAWideCellAndLinesUp(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	for i := 1; i <= 5; i++ {
		p.add("feature", "Feature "+string(rune('0'+i)), "--id", "aaaaaaaaaaaa-"+string(rune('0'+i)), "--class", "magical", "--effort", "M")
	}
	p.add("feature", "Other", "--class", "magical", "--effort", "S")
	got := p.pmoOK(matrixList...)
	// a wide cell wraps after a comma, and every line keeps to the columns the header sets
	want := "         S      M\n" +
		"-------  -----  -------------------------------\n" +
		"magical  other  aaaaaaaaaaaa-1, aaaaaaaaaaaa-2,\n" +
		"                aaaaaaaaaaaa-3, aaaaaaaaaaaa-4,\n" +
		"                aaaaaaaaaaaa-5\n"
	if got != want {
		t.Errorf("grid:\n%s\nwant:\n%s", got, want)
	}
}

func TestFind(t *testing.T) {
	t.Parallel()
	p := viewsProject(t)
	p.add("feature", "Zebra rank", "--summary", "unrelated")
	p.pmoInOK("A zebra is mentioned only here, in a body.", "add", "feature", "Body only", "--body", "-")

	hit := "merge-docs  feature  Merge docs\n  The «merge» of two branches is clean when the changes touch different…\n"
	for _, q := range []string{"merg", "merge", "MERGE", "merge docs", "merge two branches", "'merge'", `"merge"`, "merge*", "(merge)"} {
		if got := p.pmoOK("find", q); !strings.HasPrefix(got, "merge-docs  feature  Merge docs\n  ") || !strings.Contains(got, "«") {
			t.Errorf("find %q:\n%s", q, got)
		}
	}
	if got := p.pmoOK("find", "merg", "--kind", "feature"); got != hit {
		t.Errorf("find merg:\n%s\nwant:\n%s", got, hit)
	}
	// words that no item holds together, and operators and quotes, are words and never an error
	for _, q := range []string{"merge AND zebra", `"merge" OR NOT (docs`, "NEAR(a b)", `a" b`, "col:umn", "^merge", "merge)", "\\"} {
		if r := p.pmo("--quiet", "find", q); r.code != 0 || noHints(r.err) != "" {
			t.Errorf("find %q: exit %d %q", q, r.code, r.err)
		}
	}
	if r := p.pmo("find", "--", "-merge"); r.code != 0 || !strings.HasPrefix(r.out, "merge-docs") {
		t.Errorf("find -- -merge: exit %d %q %q", r.code, r.out, r.err)
	}
	if r := p.pmo("find", "zzzzzz"); r.code != 0 || r.out != "" || r.err != "" {
		t.Errorf("no hits: exit %d %q %q", r.code, r.out, r.err)
	}
	if r := p.pmo("find", "'"); r.code != 0 || r.out != "" {
		t.Errorf("a quote alone: exit %d %q", r.code, r.out)
	}
	// a title ranks above a body
	if got := p.pmoOK("find", "zebra"); !strings.HasPrefix(got, "zebra-rank  feature  Zebra rank\n") || !strings.Contains(got, "body-only  feature  Body only\n  A «zebra» is mentioned only here, in a body.") {
		t.Errorf("find zebra:\n%s", got)
	}
	checkFindMore(t, p)
}

func checkFindMore(t *testing.T, p *project) {
	t.Helper()
	// Chinese: a phrase of 2 characters or more, in a title and in a body
	if got := p.pmoOK("find", "合并"); got != "notes-文档  doc  Notes 文档\n  这是一个关于«合并»的测试文档，包含中文内容。\n" {
		t.Errorf("find 合并:\n%s", got)
	}
	for _, q := range []string{"中文内容", "文档", "测试文档 中文", "notes 合并"} {
		if got := p.pmoOK("find", q); !strings.HasPrefix(got, "notes-文档  doc  ") {
			t.Errorf("find %q:\n%s", q, got)
		}
	}
	if r := p.pmo("find", "不存在的词"); r.code != 0 || r.out != "" {
		t.Errorf("no Chinese hit: exit %d %q", r.code, r.out)
	}
	p.pmoOK("add", "task", "中文API接口", "--id", "cjk-api-task", "--note", "等待权衡handoff")
	for _, q := range []string{"API", "中文API", "权衡", "handoff"} {
		if got := p.pmoOK("find", q); !strings.Contains(got, "cjk-api-task  task  中文API接口") {
			t.Errorf("find %q:\n%s", q, got)
		}
	}
	// filters and the limit
	if got := p.pmoOK("find", "the", "--kind", "doc"); got != "" {
		t.Errorf("find the --kind doc:\n%s", got)
	}
	all := p.pmoOK("find", "the")
	if strings.Count(all, "\n") < 4 {
		t.Fatalf("find the should find several items:\n%s", all)
	}
	if one := p.pmoOK("find", "the", "--limit", "1"); strings.Count(one, "\n") != 2 {
		t.Errorf("--limit 1:\n%s", one)
	}
	if got := p.pmoOK("find", "the", "--in", "lib"); got != "" {
		t.Errorf("find the --in lib:\n%s", got)
	}
	if got := p.pmoOK("find", "agent", "--in", "app"); !strings.HasPrefix(got, "push-back  feature  Push back\n  the «agent» says what does not fit") {
		t.Errorf("find agent --in app:\n%s", got)
	}
	var hits []map[string]string
	if err := json.Unmarshal([]byte(p.pmoOK("find", "merg", "--json")), &hits); err != nil || len(hits) != 1 || hits[0]["id"] != "merge-docs" || hits[0]["kind"] != "feature" || !strings.Contains(hits[0]["snippet"], "«merge»") {
		t.Errorf("find --json: %v %v", err, hits)
	}
	if got := p.pmoOK("find", "zzzzzz", "--json"); got != "[]\n" {
		t.Errorf("find --json with no hit: %q", got)
	}
	for _, args := range [][]string{{"find"}, {"find", "x", "--limit", "0"}, {"find", "x", "--limit", "many"}} {
		if r := p.pmo(args...); r.code != 2 {
			t.Errorf("%v: exit %d, want 2", args, r.code)
		}
	}
	if r := p.pmo("find", "x", "--kind", "wizard"); r.code != 1 {
		t.Errorf("an unknown kind: exit %d", r.code)
	}
}
