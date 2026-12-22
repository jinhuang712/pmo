package main

import (
	"slices"
	"strings"
)

// howRead classifies what a pmo show invocation requested and how its output was post-processed.
func howRead(call string) (string, string) {
	head, rest, _ := strings.Cut(call, "|")
	what := "default"
	if strings.Contains(head, "--bone") {
		what = "bone"
	} else if strings.Contains(head, "--whole") {
		what = "whole"
	}
	if what != "bone" {
		if m := selectRe.FindStringSubmatch(head); m != nil {
			if strings.Contains(m[1], "body") {
				what = "the body"
			} else {
				what = "fields"
			}
		}
	}
	first := ""
	if fields := strings.Fields(rest); len(fields) > 0 {
		first = fields[0]
	}
	how, ok := pipeKinds[first]
	if !ok {
		how = "as printed"
	}
	return what, how
}

func countShowCalls(t *tally, session, text string) {
	for _, call := range invocations(text) {
		m := showInvRe.FindStringSubmatchIndex(call)
		if m == nil {
			continue
		}
		what, how := howRead(call)
		t.reads[how]++
		t.asked[what+", "+how]++
		countShownItems(t, session, call[m[2]:m[3]])
	}
}

func countShownItems(t *tally, session, rawArgs string) {
	for _, id := range itemsNamed(rawArgs) {
		t.readOf[sessionItem{session: session, item: id}]++
	}
}

// itemsNamed gives the words of a call that can be the ID of an item.
func itemsNamed(rawArgs string) []string {
	args, _, _ := strings.Cut(rawArgs, "|")
	words := strings.Fields(args)
	var ids []string
	for i := 0; i < len(words); i++ {
		word := words[i]
		if showValueFlags[word] {
			i++
			continue
		}
		if strings.HasPrefix(word, "-") {
			continue
		}
		if idWordRe.MatchString(word) && word != "title" && word != "body" && word != "summary" {
			ids = append(ids, word)
		}
	}
	return ids
}

// itemCall is a call that reads items or writes them, at its place among the shell calls of a session. The key of a
// read says what it asked for and how it was read, and a write has none.
type itemCall struct {
	shell int
	key   string
	items []string
}

func itemCalls(calls []shellCall) []itemCall {
	var out []itemCall
	for i, c := range calls {
		for _, inv := range invocations(c.input) {
			if m := showInvRe.FindStringSubmatch(inv); m != nil {
				what, how := howRead(inv)
				out = append(out, itemCall{shell: i, key: what + ", " + how, items: itemsNamed(m[1])})
			} else if m := writeRe.FindStringSubmatch(inv); m != nil {
				out = append(out, itemCall{shell: i, items: itemsNamed(m[1])})
			}
		}
	}
	return out
}

// countReadAgain counts the reads whose item the session reads again soon, with no write of it between to explain it.
// Such a read did not give what the agent needed, or the agent lost it.
func countReadAgain(t *tally, calls []shellCall) {
	all := itemCalls(calls)
	for i, read := range all {
		if read.key == "" || len(read.items) == 0 {
			continue
		}
		t.named[read.key]++
		if slices.ContainsFunc(read.items, func(id string) bool { return readsAgain(all[i+1:], id, read.shell+nextCallsWindow) }) {
			t.again[read.key]++
		}
	}
}

func readsAgain(later []itemCall, id string, lastShell int) bool {
	for _, c := range later {
		if c.shell > lastShell {
			return false
		}
		if slices.Contains(c.items, id) {
			return c.key != ""
		}
	}
	return false
}
