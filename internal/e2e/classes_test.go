package e2e

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const classesSetup = `
add issue "Which way to go" --class discussion --priority P2
add issue "Write it down" --priority P1
add issue "No hurry"
add bug "It broke" --priority P0
add issue "Old talk" --class discussion --status verified --proof "the owner"
`

func TestAnIssueHasAClass(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(classesSetup, "batch")
	wantLines(t, p.pmoOK("list", "--class", "discussion"), "which-way-to-go  1  idea  P2  issue  Which way to go")
	if r := p.pmo("set", "no-hurry", "class=magical"); r.code == 0 || !strings.Contains(r.err, "is not one of: discussion, todo") {
		t.Errorf("an issue took the class of a feature: %d %s", r.code, r.err)
	}
	if out := p.pmoOK("list", "issue", "--open", "--by", "status,class"); !strings.Contains(out, "discussion") || !strings.Contains(out, "which-way-to-go") {
		t.Errorf("the stages by class leave an issue out:\n%s", out)
	}
}

// The titles in the order of the page, and the groups they stand under.
var issueOrderRe = regexp.MustCompile(`<h2 class="head[^"]*">(?:<svg.*?</svg>|<span class="icon"></span>|<span class="twig-node[^"]*">[0-9]+</span>)(?:<span>)?(?:<span class="kind">[^<]*</span>)?([A-Za-z0-9 ]+)|<span class="row-title">([^<]+)</span>`)

func issueOrder(dom string) string {
	_, list, _ := strings.Cut(dom, `class="body"`)
	list, _, _ = strings.Cut(list, `id="side"`)
	var out []string
	for _, m := range issueOrderRe.FindAllStringSubmatch(list, -1) {
		if m[1] != "" {
			out = append(out, m[1]+":")
		} else {
			out = append(out, m[2])
		}
	}
	return strings.Join(out, " | ")
}

func TestDashboardGroupsIssuesByClassAndByPriority(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(classesSetup, "batch")
	p.pmoOK("dashboard")
	page := filepath.Join(p.dir, "pmo.html")
	for hash, want := range map[string]string{
		"panel=issues":                "Discussion: | Which way to go | Bug: | It broke | Todo: | Write it down | No hurry",
		"panel=issues&group=priority": "P0: | It broke | P1: | Write it down | P2: | Which way to go | No priority: | No hurry",
	} {
		dom := dumpDOM(t, page, hash)
		if got := issueOrder(dom); !strings.HasPrefix(got, want) {
			t.Errorf("#%s\n got %s\nwant %s", hash, got, want)
		}
	}
	// the labels of a row come before its status, and its status before its title
	row := regexp.MustCompile(`data-id="it-broke"[^>]*><span class="slot slot-type">.*?data-sym="bug".*?data-sym="s-idea".*?<span class="row-title">It broke`)
	if dom := dumpDOM(t, page, "panel=issues&group=priority"); !row.MatchString(dom) {
		t.Error("the class of an issue does not stand before its title")
	}
}

// The list follows the filter, the grouping and the sorting that its address names.
func TestDashboardArrangesAList(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(classesSetup+`
add checkpoint "First light"
plan it-broke --in first-light
`, "batch")
	p.pmoOK("dashboard")
	page := filepath.Join(p.dir, "pmo.html")
	for hash, want := range map[string]string{
		"panel=issues&pick=type.bug,type.discussion":                  "Discussion: | Which way to go | Bug: | It broke | 1 verified: | Old talk",
		"panel=issues&pick=type.bug,priority.P1":                      "",
		"panel=issues&pick=status.verified":                           "1 verified: | Old talk",
		"panel=issues&group=none&sort=title&open=1":                   "It broke | No hurry | Which way to go | Write it down",
		"panel=issues&group=none&sort=-title&open=1":                  "Write it down | Which way to go | No hurry | It broke",
		"panel=issues&group=none":                                     "It broke | Write it down | Which way to go | No hurry | Old talk",
		"panel=issues&group=checkpoint&open=1":                        "First light: | It broke | No checkpoint: | Write it down | Which way to go | No hurry",
		"panel=issues&group=status&sort=title":                        "Idea: | It broke | No hurry | Which way to go | Write it down | Verified: | Old talk",
		"panel=issues&group=nothing&sort=nothing&pick=nothing&view=x": "Discussion: | Which way to go | Bug: | It broke | Todo: | Write it down | No hurry | 1 verified: | Old talk",
	} {
		t.Run(hash, func(t *testing.T) {
			t.Parallel()
			if got := issueOrder(dumpDOM(t, page, hash)); got != want {
				t.Errorf("#%s\n got %s\nwant %s", hash, got, want)
			}
		})
	}
}

var keyRe = regexp.MustCompile(`<a class="key( is-off)?"[^>]*>.*?data-sym="([^"]+)".*?<b class="key-num"[^>]*>(\d+)</b></a>`)

// The numbers that filter a list: each says what the list would show of it, and a pale one is left out.
func TestDashboardFiltersByItsNumbers(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(classesSetup, "batch")
	p.pmoOK("dashboard")
	page := filepath.Join(p.dir, "pmo.html")
	for hash, want := range map[string]string{
		"panel=issues":                      "p0 1, p1 1, p2 1, p9 1, discussion 1, bug 1, todo 2, s-idea 4, s-verified 1",
		"panel=issues&pick=type.todo":       "(p0 0), p1 1, (p2 0), p9 1, (discussion 1), (bug 1), todo 2, s-idea 2, (s-verified 0)",
		"panel=issues&pick=status.verified": "(p0 0), (p1 0), (p2 0), (p9 0), discussion 1, (bug 0), (todo 0), (s-idea 4), s-verified 1",
		"panel=issues&open=1":               "p0 1, p1 1, p2 1, p9 1, discussion 1, bug 1, todo 2, s-idea 4, (s-verified 0)",
	} {
		t.Run(hash, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, m := range keyRe.FindAllStringSubmatch(dumpDOM(t, page, hash), -1) {
				key := m[2] + " " + m[3]
				if m[1] != "" {
					key = "(" + key + ")"
				}
				got = append(got, key)
			}
			if strings.Join(got, ", ") != want {
				t.Errorf("#%s\n got %s\nwant %s", hash, strings.Join(got, ", "), want)
			}
		})
	}
}

// A type that the page does not know, such as one of a later pmo, is shown like the others, with a letter as its symbol.
func TestDashboardShowsATypeItDoesNotKnow(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(classesSetup, "batch")
	p.pmoOK("set", "no-hurry", "class=todo")
	p.putStore(strings.Replace(p.storeText(), "class: todo", "class: question", 1))
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "panel=issues")
	if got, want := issueOrder(dom), "Todo: | Write it down | Question: | No hurry"; !strings.Contains(got, want) {
		t.Errorf("got %s\nwant %s in it", got, want)
	}
	if !strings.Contains(dom, `data-means="t-question"`) || !regexp.MustCompile(`<text [^>]*>Q</text>`).MatchString(dom) {
		t.Error("the type has no symbol, or the legend does not say what it means")
	}
}

// TestAnItemWithNoClassCountsAsTheDefaultOfItsKind pins that every read that compares classes reads the class an item
// counts as, normal for a feature and todo for an issue, while the stored field stays empty where a read prints it.
func TestAnItemWithNoClassCountsAsTheDefaultOfItsKind(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add feature "Loved" --id loved --class magical --effort S
add feature "Plain" --id plain --effort S
add issue "Ask" --id ask --class discussion
add issue "Do" --id do
`, "batch")
	if got, want := p.pmoOK("list", "feature", "--by", "class,effort"), "         S\n"+
		"-------  -----\n"+
		"magical  loved\n"+
		"normal   plain\n"; got != want {
		t.Errorf("--by class,effort:\n%s\nwant:\n%s", got, want)
	}
	if got, want := p.pmoOK("list", "issue", "--by", "class", "--count"), "class: discussion (1)\nclass: todo (1)\n"; got != want {
		t.Errorf("--by class --count:\n%s\nwant:\n%s", got, want)
	}
	wantLines(t, p.pmoOK("list", "--class", "normal", "--no-ids"), "Plain")
	wantLines(t, p.pmoOK("list", "--class", "todo", "--no-ids"), "Do")
	// the class it counts as orders it, and the class it stores is what --select prints and --missing finds
	if got, want := p.pmoOK("list", "--sort", "class", "--select", "class"), "loved  1  idea  -  feature  Loved  class=magical\n"+
		"plain  2  idea  -  feature  Plain  class=-\n"+
		"ask  1  idea  -  issue  Ask  class=discussion\n"+
		"do  2  idea  -  issue  Do  class=-\n"; got != want {
		t.Errorf("--sort class:\n%s\nwant:\n%s", got, want)
	}
	wantLines(t, p.pmoOK("list", "--missing", "class", "--no-ids"), "Do")
}
