package main

import (
	"regexp"
	"strings"
)

// beforeRunRe matches a line up to a word that the shell runs: nothing, a sign that ends a command or opens a quote
// or a group, or a word that takes a command, each perhaps with variables set for it.
var beforeRunRe = regexp.MustCompile("(?:\\A|[;|&(){}!\"'`]|\\b(?:do|then|else|if|while|until|time|exec|command|env|sudo|xargs))\\s*(?:\\w+=\\S*\\s+)*\\z")

// beforeRunMax is how much of a line before a word is read. A line of a script may hold a whole file.
const beforeRunMax = 200

// pmoRuns finds each run of pmo in the text of a call, with the word after pmo as its first group. A word that is no
// command of pmo counts where the shell would run it, so that a wrong guess of an agent is seen. Elsewhere pmo stands
// in a list of names, such as those of the repositories that a loop goes through.
func pmoRuns(text string) [][]int {
	var runs [][]int
	for _, m := range findPMOMatches(looseRe, text) {
		if knownCommands[text[m[2]:m[3]]] || startsCommand(text[:m[0]]) {
			runs = append(runs, m)
		}
	}
	return runs
}

func runsPMO(text string) bool { return len(pmoRuns(text)) > 0 }

func startsCommand(before string) bool {
	line := before[strings.LastIndexByte(before, '\n')+1:]
	if len(line) > beforeRunMax {
		line = "x" + line[len(line)-beforeRunMax:] // no longer the start of the line
	}
	return beforeRunRe.MatchString(line)
}
