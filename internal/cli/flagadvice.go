package cli

import (
	"flag"
	"strings"
)

// flagSynonyms maps commonly guessed flag names to the flag name pmo uses, applied only when the command actually
// registers the target flag.
var flagSynonyms = map[string]string{
	"parent":      "in",
	"module":      "in",
	"under":       "in",
	"checkpoint":  "in",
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
	if target, ok := flagSynonyms[name]; ok && c.fs.Lookup(target) != nil {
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

func (c *call) specificFlagAdvice(name string, pos []string) (string, bool) {
	if c.name == "add" && name == "checkpoint" {
		if len(pos) > 0 && c.p.DeliveryWork(pos[0]) {
			return "; add puts the item in no checkpoint: run pmo plan <id> --in <checkpoint> after it, or both in one pmo batch", true
		}
		return "", true
	}
	if (c.name == "list" || c.name == "tree") && name == "title" {
		return "; use --titles to print titles only, or pmo find <text> to search by title", true
	}
	if c.name == "tree" && name == "summary" {
		return "; tree prints summaries by default", true
	}
	return "", false
}

const (
	minCloseFlagLen  = 3
	maxCloseFlagDist = 2
	closeFlagDivisor = 3
)

func (c *call) pluralFlagMatch(name string) string {
	if singular, ok := strings.CutSuffix(name, "s"); ok && singular != "" && c.fs.Lookup(singular) != nil {
		return singular
	}
	if c.fs.Lookup(name+"s") != nil {
		return name + "s"
	}
	return ""
}

func (c *call) closestFlag(name string) string {
	if len(name) < minCloseFlagLen {
		return ""
	}
	bestName := ""
	bestDist := maxCloseFlagDist + 1
	tied := false
	c.fs.VisitAll(func(f *flag.Flag) {
		if len(f.Name) < minCloseFlagLen {
			return
		}
		d := editDistance(name, f.Name)
		limit := max(1, max(len(name), len(f.Name))/closeFlagDivisor)
		if d > limit || d > maxCloseFlagDist {
			return
		}
		if d < bestDist {
			bestDist, bestName, tied = d, f.Name, false
		} else if d == bestDist {
			tied = true
		}
	})
	if tied {
		return ""
	}
	return bestName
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
