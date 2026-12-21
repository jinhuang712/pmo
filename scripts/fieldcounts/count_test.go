package main

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

func tallySyntheticSession(t *testing.T) *tally {
	t.Helper()
	raw := strings.Join(syntheticSessionLines(t), "\n") + "\n"
	calls, replies, anyEvent, err := readSession(strings.NewReader(raw), testSince, testUntil)
	if err != nil {
		t.Fatal(err)
	}
	if !anyEvent {
		t.Fatal("expected anyEvent to be true")
	}
	got := newTally()
	countSession(got, "one", calls, replies, []string{testLeaked})
	return got
}

func TestCountSessionCommandsAndReads(t *testing.T) {
	got := tallySyntheticSession(t)
	if got.shell != 4 || got.calls != 6 || got.thrown != 1 || got.plain != 1 {
		t.Fatalf("counts = (shell %d, calls %d, thrown %d, plain %d), want (4, 6, 1, 1)", got.shell, got.calls, got.thrown, got.plain)
	}
	if !maps.Equal(got.noCommand, map[string]int{"files": 1}) {
		t.Errorf("noCommand = %v, want map[files:1]", got.noCommand)
	}
	wantCmd := map[string]int{"show": 2, "list": 1, "find": 1, "summary": 1, "plan": 1}
	if !maps.Equal(got.command, wantCmd) {
		t.Errorf("command = %v, want %v", got.command, wantCmd)
	}
	if !maps.Equal(got.reads, map[string]int{"cut": 1, "searched": 1}) {
		t.Errorf("reads = %v, want map[cut:1 searched:1]", got.reads)
	}
	if !maps.Equal(got.asked, map[string]int{"the body, cut": 1, "default, searched": 1}) {
		t.Errorf("asked = %v", got.asked)
	}
	if got.readOf[sessionItem{session: "one", item: "first-item"}] != 2 || got.readOf[sessionItem{session: "one", item: "second-item"}] != 1 {
		t.Errorf("readOf = %v", got.readOf)
	}
}

func TestCountSessionHintsFailuresAndLeaks(t *testing.T) {
	got := tallySyntheticSession(t)
	if got.failedLines != 1 || got.failedCalls != 1 {
		t.Errorf("failed = (%d, %d), want (1, 1)", got.failedLines, got.failedCalls)
	}
	if !maps.Equal(got.failure, map[string]int{"find: unknown flag --whole": 1}) {
		t.Errorf("failure = %v", got.failure)
	}
	if got.hints != 2 || got.withCue != 2 || got.cueAlone != 1 {
		t.Errorf("hints = (%d, %d, %d), want (2, 2, 1)", got.hints, got.withCue, got.cueAlone)
	}
	if got.seen["unplanned open"] != 1 || got.acted["unplanned open"] != 1 {
		t.Errorf("followed unplanned open = (%d, %d), want (1, 1)", got.seen["unplanned open"], got.acted["unplanned open"])
	}
	if got.replies != 2 || got.leaks != 1 || got.commandsShown != 1 {
		t.Errorf("replies=%d leaks=%d commandsShown=%d, want 2, 1, 1", got.replies, got.leaks, got.commandsShown)
	}
}

func TestInvocationsHowReadAndRuneTruncation(t *testing.T) {
	text := "pmo list --open | wc -l && pmo show an-item 2>/dev/null; echo pmo"
	wantInv := []string{"pmo list --open | wc -l ", "pmo show an-item 2>/dev/null"}
	if got := invocations(text); !slices.Equal(got, wantInv) {
		t.Errorf("invocations = %#v, want %#v", got, wantInv)
	}
	if got := invocations("xpmo pmo show an-item"); !slices.Equal(got, []string{"pmo show an-item"}) {
		t.Errorf("prefixed invocations = %#v", got)
	}

	cases := []struct{ call, what, how string }{
		{"pmo show a --select status,proof", "fields", "as printed"},
		{"pmo show a --whole | python3 cut.py", "whole", "sliced"},
		{"pmo show a --json --select body | tail -3", "the body", "cut"},
		{"pmo show a --bone", "bone", "as printed"},
	}
	for _, tc := range cases {
		if what, how := howRead(tc.call); what != tc.what || how != tc.how {
			t.Errorf("howRead(%q) = (%q, %q), want (%q, %q)", tc.call, what, how, tc.what, tc.how)
		}
	}

	// || splits two show reads, and flag values like --select/--at do not enter item rankings.
	orTally := newTally()
	countShowCalls(orTally, "s", "pmo show alpha-one --select owner-via --at head-ref || pmo show beta-two --bone")
	if orTally.reads["as printed"] != 2 || orTally.asked["bone, as printed"] != 1 {
		t.Errorf("|| show reads = (reads %v, asked %v)", orTally.reads, orTally.asked)
	}
	if orTally.readOf[sessionItem{session: "s", item: "owner-via"}] != 0 || orTally.readOf[sessionItem{session: "s", item: "head-ref"}] != 0 {
		t.Errorf("option values leaked into readOf: %v", orTally.readOf)
	}
	if orTally.readOf[sessionItem{session: "s", item: "alpha-one"}] != 1 || orTally.readOf[sessionItem{session: "s", item: "beta-two"}] != 1 {
		t.Errorf("items missing from readOf: %v", orTally.readOf)
	}

	// Reply leak detection catches all pmo commands, including summary/find/batch.
	replyTally := newTally()
	countReplies(replyTally, []string{"Try pmo summary or pmo find next.", "All good in plain words."}, nil)
	if replyTally.commandsShown != 1 {
		t.Errorf("commandsShown = %d, want 1", replyTally.commandsShown)
	}

	hintLine := "pmo: hint: 12 unplanned open — run pmo list --open --schedulable true --owner :none"
	got := newTally()
	countOutput(got, hintLine)
	wantKey := "N unplanned open — run pmo list --open --schedulable true --owner :non"
	if got.hint[wantKey] != 1 {
		t.Errorf("hint keys = %v, want %q", got.hint, wantKey)
	}
}
