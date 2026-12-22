package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	shareAt    = "2026-01-02T10:00:00"
	aloneCall  = "pmo show an-item" // 4 tokens
	mixedCall  = "ls; pmo show abc" // 4 tokens
	compaction = `{"type":"system","subtype":"compact_boundary","isSidechain":false}`
)

func words(n int) string { return strings.Repeat("word", n) }

// claudeAnswer is a response that read a context of 1000 tokens, most of them from the cache.
func claudeAnswer(t *testing.T, id string) string {
	t.Helper()
	message := claudeText(id, "tool_use", "Next.")
	message["usage"] = map[string]any{"input_tokens": 10, "cache_creation_input_tokens": 90, "cache_read_input_tokens": 900}
	return claudeLine(t, "assistant", shareAt, false, message)
}

func claudeShareLines(t *testing.T) []string {
	t.Helper()
	skill := ("Base directory for this skill: /home/me/skills/pmo\n" + words(100))[:200] // 50 tokens
	return []string{
		claudeLine(t, "user", shareAt, false, claudeText("", "", skill)),
		claudeAnswer(t, "r1"), // 50
		claudeAnswer(t, "r1"), // the next block of the same response
		claudeLine(t, "assistant", shareAt, false, claudeUse("a", aloneCall)),
		claudeLine(t, "user", shareAt, false, claudeResult("a", words(96))),
		claudeAnswer(t, "r2"), // 150
		claudeLine(t, "assistant", shareAt, false, claudeUse("b", mixedCall)),
		claudeLine(t, "user", shareAt, false, claudeResult("b", words(196))),
		claudeLine(t, "assistant", shareAt, false, claudeUse("c", "ls -l")),
		claudeLine(t, "user", shareAt, false, claudeResult("c", words(500))),
		claudeAnswer(t, "r3"), // 350, or 150 without the mixed call
		compaction,
		claudeAnswer(t, "r4"), // 0
	}
}

func readContext(t *testing.T, lines []string) contextRead {
	t.Helper()
	got, err := newSessionReader(testSince, testUntil).read(strings.NewReader(strings.Join(lines, "\n") + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	return got.context
}

func TestTextOfPMOCountsAtEachResponseUntilACompaction(t *testing.T) {
	want := contextRead{
		responses: 4, input: 4000,
		ofPMO: pmoText{most: 50 + 150 + 350, least: 50 + 150 + 150},
		taken: pmoText{most: 350, least: 150},
	}
	if got := readContext(t, claudeShareLines(t)); got != want {
		t.Errorf("context = %+v, want %+v", got, want)
	}
}

// Codex tells the usage of a response after the output of the calls in it, and may tell it twice.
func TestCodexReadsAnOutputFromTheNextResponseOn(t *testing.T) {
	usage := func(total int) string {
		return makeEvent(t, shareAt, map[string]any{"type": "token_count", "info": map[string]any{
			"total_token_usage": map[string]any{"input_tokens": total}, "last_token_usage": map[string]any{"input_tokens": 1000},
		}})
	}
	output := []map[string]any{{"type": "input_text", "text": words(50)}, {"type": "input_text", "text": words(46)}}
	call := func(id, input string) []string {
		return []string{
			makeEvent(t, shareAt, map[string]any{"type": "custom_tool_call", "call_id": id, "input": input}),
			makeEvent(t, shareAt, map[string]any{"type": "custom_tool_call_output", "call_id": id, "output": output}),
		}
	}
	lines := append(call("a", aloneCall), usage(1000), usage(1000)) // 0
	lines = append(append(lines, call("b", "ls")...), usage(2000))  // 100, and the line break between the blocks
	lines = append(lines, `{"type":"compacted","payload":{}}`, makeReply(t, shareAt, "Done."), usage(3000))
	got := readContext(t, lines)
	if got.responses != 3 || got.input != 3000 || got.ofPMO.most != 100.25 || got.ofPMO.least != 100.25 {
		t.Errorf("context = %+v, want 3 responses that read 3000 tokens, 100.25 of them from pmo", got)
	}
}

func TestOnlyPMOKnowsACallThatRunsNothingElse(t *testing.T) {
	for input, want := range map[string]bool{
		aloneCall: true,
		"cd /home/me/app && pmo list --open | head -5; echo ---\npmo summary": true,
		"cat ~/.agents/skills/pmo/SKILL.md":                                   true,
		"await eval(load('here'))(`pmo show an-item | tail -8`,400,3500)":     true,
		"await eval(load('here'))(`git log -3; pmo show an-item`,400,3500)":   false,
		mixedCall: false,
	} {
		if got := onlyPMO(input); got != want {
			t.Errorf("onlyPMO(%q) = %v, want %v", input, got, want)
		}
	}
}

func TestReportGivesTheShareOfTheSessionsThatCount(t *testing.T) {
	first, copied, left := t.TempDir(), t.TempDir(), t.TempDir()
	raw := strings.Join(claudeShareLines(t), "\n") + "\n"
	other := strings.Join([]string{
		`{"type":"user","cwd":"/home/me/pmo/sub","message":{"content":"Begin."}}`,
		claudeLine(t, "assistant", shareAt, false, claudeUse("z", aloneCall)),
		claudeLine(t, "user", shareAt, false, claudeResult("z", words(96))),
		claudeAnswer(t, "z1"),
	}, "\n") + "\n"
	for folder, text := range map[string]string{first: raw, copied: raw, left: other} {
		if err := os.WriteFile(filepath.Join(folder, "session.jsonl"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	args := []string{
		"--sessions", left, "--sessions", first, "--sessions", copied, "--leave-out", "/home/me/pmo",
		"--since", "2026-01-02 00:00", "--until", "2026-01-03 00:00",
	}
	if err := run(args, time.UTC, &stdout, &stderr); err != nil {
		t.Fatalf("run failed: %v (stderr: %s)", err, stderr.String())
	}
	for _, want := range []string{"in the 1 sessions that held text of pmo: 4 responses, 0.0 million tokens", "13.75%  at most", "8.75%  at least"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout.String())
		}
	}
}
