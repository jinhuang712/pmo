package cli

import (
	"flag"
	"strings"
)

// flagSynonyms maps commonly guessed flag names to the flag name pmo uses, applied only when the command actually
// offers the target flag.
var flagSynonyms = map[string]string{
	"parent":      "in",
	"under":       "in",
	"full":        "whole",
	"all":         "whole",
	"fields":      "select",
	"columns":     "select",
	"no-id":       "no-ids",
	"skeleton":    "bone",
	"body-append": "append",
}

// flagAdvice names the flag of the current command that does what an unknown flag likely meant.
func (c *call) flagAdvice(name string, pos []string) string {
	if msg, handled := c.specificFlagAdvice(name, pos); handled {
		return msg
	}
	if target, ok := flagSynonyms[name]; ok && c.offersFlag(target) {
		return "; use --" + target
	}
	if target := c.pluralFlagMatch(name); target != "" {
		return "; use --" + target
	}
	if closeName := c.closestFlag(name); closeName != "" {
		return "; did you mean --" + closeName + "?"
	}
	return ""
}

func (c *call) offersFlag(name string) bool {
	if c.fs.Lookup(name) == nil {
		return false
	}
	if name == noIDsFlag && !takesNoIDs(c.name) {
		return false
	}
	if name == "select" && !takesSelect(c.name) {
		return false
	}
	return true
}

func (c *call) specificFlagAdvice(name string, pos []string) (string, bool) {
	switch name {
	case "checkpoint":
		return c.checkpointFlagAdvice(pos)
	case "module":
		return c.moduleFlagAdvice()
	case "title":
		if c.name == "list" || c.name == "tree" {
			return "; use --titles to print titles only, or pmo find <text> to search by title", true
		}
	case "summary":
		if c.name == "tree" {
			return "; tree prints summaries by default", true
		}
	}
	return "", false
}

func (c *call) checkpointFlagAdvice(pos []string) (string, bool) {
	switch c.name {
	case "add":
		if len(pos) > 0 && c.p.DeliveryWork(pos[0]) {
			return "; add puts the item in no checkpoint: run pmo plan <id> --in <checkpoint> after it, or both in one pmo batch", true
		}
		return "", true
	case "plan":
		return "; use --in", true
	case "summary":
		return "", true
	}
	return "", false
}

func (c *call) moduleFlagAdvice() (string, bool) {
	if c.name == "plan" {
		return "", true
	}
	if c.offersFlag("in") {
		return "; use --in", true
	}
	return "", false
}

const (
	minCloseFlagLen  = 3
	maxCloseFlagDist = 2
	closeFlagDivisor = 3
)

func (c *call) pluralFlagMatch(name string) string {
	if singular, ok := strings.CutSuffix(name, "s"); ok && singular != "" && c.offersFlag(singular) {
		return singular
	}
	if c.offersFlag(name + "s") {
		return name + "s"
	}
	return ""
}

func (c *call) closestFlag(name string) string {
	if len(name) < minCloseFlagLen {
		return ""
	}
	best := flagMatch{dist: maxCloseFlagDist + 1}
	for _, cand := range c.flagCandidates() {
		best.consider(name, cand)
	}
	if best.tied {
		return ""
	}
	return best.name
}

func (c *call) flagCandidates() []string {
	var out []string
	c.visitOffered(func(f *flag.Flag) { out = append(out, f.Name) })
	if c.name == "set" {
		out = append(out, setFields...)
	}
	return out
}

type flagMatch struct {
	name string
	dist int
	tied bool
}

func (m *flagMatch) consider(name, cand string) {
	if len(cand) < minCloseFlagLen {
		return
	}
	d := editDistance(name, cand)
	limit := max(1, max(len(name), len(cand))/closeFlagDivisor)
	if d > limit || d > maxCloseFlagDist {
		return
	}
	if d < m.dist {
		m.dist, m.name, m.tied = d, cand, false
	} else if d == m.dist && cand != m.name {
		m.tied = true
	}
}

// editDistance computes optimal string alignment distance (insert, delete, substitute, adjacent transpose) on bytes.
func editDistance(a, b string) int {
	na, nb := len(a), len(b)
	prev2 := make([]int, nb+1)
	prev := make([]int, nb+1)
	cur := make([]int, nb+1)
	for j := range nb + 1 {
		prev[j] = j
	}
	for i := 1; i <= na; i++ {
		cur[0] = i
		for j := 1; j <= nb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			best := min(prev[j]+1, min(cur[j-1]+1, prev[j-1]+cost))
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				best = min(best, prev2[j-2]+1)
			}
			cur[j] = best
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[nb]
}
