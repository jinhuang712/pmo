package main

import (
	"maps"
	"strings"
	"testing"
)

// A wrong guess at a command counts where the shell runs it. A name that follows pmo in a list or in prose is no run.
func TestARunOfPMOIsToldFromAListOfNames(t *testing.T) {
	for text, want := range map[string]int{
		"pmo statuses":                          1,
		"cd app && pmo statuses":                1,
		"for p in one two; do pmo statuses":     1,
		"FOO=1 pmo statuses; pmo list":          2,
		"n=$(pmo statuses | wc -l)":             1,
		`tools.exec({cmd:"pmo statuses"})`:      1,
		"xargs pmo show <ids":                   1,
		"time bin/run | pmo --json show a-b":    1,
		"for r in one pmo two; do ls $r; done":  0,
		"for r in one pmo\ndo ls $r; done":      0,
		"ls one pmo two":                        0,
		"which go pmo gofmt":                    0,
		`git commit -m "Say what pmo writes"`:   0,
		"browser -s=pmo open page":              0,
		strings.Repeat("a ", 200) + "pmo works": 0,
	} {
		if got := len(pmoRuns(text)); got != want {
			t.Errorf("pmoRuns(%q) = %d runs, want %d", text, got, want)
		}
	}
}

// What a list of names prints is no text of pmo, so it adds nothing to the calls or to the share.
func TestAListOfNamesAddsNothingToTheShare(t *testing.T) {
	const names = "for r in one pmo two; do cat $r/README.md; done"
	m := newContextMeter()
	m.call("a", names)
	if added := m.answer("a", strings.Repeat("words ", 1000)); added != (pmoText{}) {
		t.Errorf("the list of names added %+v", added)
	}
	got := newTally()
	countSession(got, "one", []shellCall{{input: "pmo statuses\n" + names}}, nil, nil)
	if got.calls != 0 || !maps.Equal(got.noCommand, map[string]int{"statuses": 1}) {
		t.Errorf("calls %d and words that are no command %v, want 0 and statuses alone", got.calls, got.noCommand)
	}
}

// The reminder to speak plainly counts in both of its forms, and only a hint counts as a hint.
func TestTheReminderCountsOnAHintLineAndOnANoteLine(t *testing.T) {
	got := newTally()
	countOutput(got, "pmo: hint: 2 unplanned open; "+cueText+"\npmo: note: "+cueText+": leave out IDs\npmo: note: nothing else\n")
	if got.hints != 1 || got.withCue != 1 || got.cueNotes != 1 {
		t.Errorf("hints %d, with the cue %d, notes with the cue %d, want 1 of each", got.hints, got.withCue, got.cueNotes)
	}
}
