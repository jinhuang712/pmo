package e2e

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	symbolRe = regexp.MustCompile(`data-sym="([^"]+)"`)
	meansRe  = regexp.MustCompile(`data-means="([^"]+)"`)
	// a type in a word: the title inside a symbol shows only under the pointer
	typeWordRe = regexp.MustCompile(`<(span|b|a)\b[^>]*>(magical|must-have)<`)
)

func names(re *regexp.Regexp, text string) map[string]bool {
	out := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		out[m[1]] = true
	}
	return out
}

// Every symbol in the list of a panel stands in the legend, and a row says its type with the symbol alone.
func TestDashboardHasALegendOfItsSymbols(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := goalsProject(t)
	p.pmoInOK(`
add feature "Look inside" --class magical --priority P1
add feature "Stay" --class must-have
add issue "Slow" --priority P2
add issue "Odd"
`, "batch")
	p.pmoOK("dashboard")
	page := filepath.Join(p.dir, "pmo.html")
	for _, hash := range []string{"panel=roadmap", "panel=goals", "panel=features", "panel=features&view=board", "panel=issues", "panel=tasks"} {
		t.Run(hash, func(t *testing.T) {
			t.Parallel()
			dom := dumpDOM(t, page, hash)
			_, rest, _ := strings.Cut(dom, `id="mid"`)
			list, rest, _ := strings.Cut(rest, `id="side"`)
			_, legend, _ := strings.Cut(rest, `id="legend"`)
			legend, _, _ = strings.Cut(legend, "</ul>")
			means := names(meansRe, legend)
			if len(means) < 2 {
				t.Errorf("#%s has no legend", hash)
			}
			for sym := range names(symbolRe, list) {
				if !means[sym] {
					t.Errorf("#%s: the legend does not say what %s means", hash, sym)
				}
			}
			if typeWordRe.MatchString(list) {
				t.Errorf("#%s says a type in a word beside its symbol", hash)
			}
			if strings.HasPrefix(hash, "panel=features") && !means["t-magical"] {
				t.Errorf("#%s does not show the type of a feature", hash)
			}
		})
	}
}
