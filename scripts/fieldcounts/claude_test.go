package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// claudeLine is one line of a Claude Code session. An empty when leaves the line without a time, as a copy of a request is.
func claudeLine(t *testing.T, kind, when string, sidechain bool, message map[string]any) string {
	t.Helper()
	line := map[string]any{"type": kind, "isSidechain": sidechain, "message": message}
	if when != "" {
		line["timestamp"] = when + ".000Z"
	}
	data, err := json.Marshal(line)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func claudeUse(id, command string) map[string]any {
	return map[string]any{
		"id": "m-" + id, "role": "assistant", "stop_reason": "tool_use",
		"content": []map[string]any{{"type": "tool_use", "id": id, "name": "Bash", "input": map[string]any{"command": command}}},
	}
}

func claudeResult(id string, content any) map[string]any {
	return map[string]any{"role": "user", "content": []map[string]any{{"type": "tool_result", "tool_use_id": id, "content": content}}}
}

func claudeText(id, stop, text string) map[string]any {
	return map[string]any{"id": id, "role": "assistant", "stop_reason": stop, "content": []map[string]any{{"type": "text", "text": text}}}
}

func syntheticClaudeLines(t *testing.T) []string {
	t.Helper()
	const at = "2026-01-02T10:00:00"
	return []string{
		claudeLine(t, "assistant", at, false, claudeUse("a", "pmo show first-item 2>&1 | head -5\npmo find x --whole")),
		claudeLine(t, "api-request-blob", "", false, claudeUse("a", "pmo show first-item 2>&1 | head -5\npmo find x --whole")),
		claudeLine(t, "user", at, false, claudeResult("a", "pmo: failed: find: unknown flag --whole\n")),
		claudeLine(t, "assistant", at, false, claudeUse("b", "pmo show first-item --whole")),
		claudeLine(t, "user", at, false, claudeResult("b", []map[string]any{{"type": "text", "text": "pmo: hint: 2 unplanned open — run it\n"}})),
		claudeLine(t, "assistant", "2026-01-01T10:00:00", false, claudeUse("c", "pmo show before-the-window")),
		claudeLine(t, "assistant", at, false, claudeText("r1", "tool_use", "Now I run pmo show on it.")),
		claudeLine(t, "assistant", at, true, claudeText("r2", "end_turn", "To the agent that asked: "+testLeaked)),
		claudeLine(t, "assistant", at, false, claudeText("r3", "end_turn", "It works now.")),
	}
}

func TestClaudeSessionCountsAsACodexOne(t *testing.T) {
	r := newSessionReader(testSince, testUntil)
	got, err := r.read(strings.NewReader(strings.Join(syntheticClaudeLines(t), "\n") + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !got.anyEvent || len(got.calls) != 2 {
		t.Fatalf("read = (anyEvent %v, calls %d), want (true, 2)", got.anyEvent, len(got.calls))
	}
	if len(got.replies) != 1 || got.replies[0] != "It works now." {
		t.Errorf("replies = %q, want the last word to the person alone", got.replies)
	}
	sum := newTally()
	countSession(sum, "one", got.calls, got.replies, []string{testLeaked})
	if !maps.Equal(sum.asked, map[string]int{"default, cut": 1, "whole, as printed": 1}) {
		t.Errorf("asked = %v", sum.asked)
	}
	if sum.failedLines != 1 || sum.hints != 1 || sum.leaks != 0 {
		t.Errorf("(failed %d, hints %d, leaks %d), want (1, 1, 0)", sum.failedLines, sum.hints, sum.leaks)
	}
}

// A session that is resumed or forked starts with a copy of the one before it, under the same IDs.
func TestACopiedSessionIsCountedOnce(t *testing.T) {
	dir := t.TempDir()
	first, second := filepath.Join(dir, "first"), filepath.Join(dir, "second")
	raw := strings.Join(syntheticClaudeLines(t), "\n") + "\n"
	more := claudeLine(t, "assistant", "2026-01-02T11:00:00", false, claudeUse("d", "pmo summary")) + "\n" +
		claudeLine(t, "user", "2026-01-02T11:00:00", false, claudeResult("d", "")) + "\n"
	for path, text := range map[string]string{first: raw, second: raw + more} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "session.jsonl"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	args := []string{"--sessions", first, "--sessions", second, "--since", "2026-01-02 00:00", "--until", "2026-01-03 00:00"}
	if err := run(args, time.UTC, &stdout, &stderr); err != nil {
		t.Fatalf("run failed: %v (stderr: %s)", err, stderr.String())
	}
	for _, want := range []string{
		"sessions 2, with pmo 2; shell calls with pmo 3; calls of pmo 4",
		"replies to a person 1; with an ID of 0 looked for: 0; with a pmo command: 0",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout.String())
		}
	}
}
