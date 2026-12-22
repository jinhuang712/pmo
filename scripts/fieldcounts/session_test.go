package main

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

const (
	testSince  = "2026-01-02T00:00:00"
	testUntil  = "2026-01-03T00:00:00"
	testLeaked = "the-first-import-works"
)

func readOne(r io.Reader) ([]shellCall, []string, bool, error) {
	got, err := newSessionReader(testSince, testUntil).read(r)
	return got.calls, got.replies, got.anyEvent, err
}

func makeEvent(t *testing.T, when string, payload map[string]any) string {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"timestamp": when + ".000Z",
		"payload":   payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func makeCall(t *testing.T, when, callID, input, output string) []string {
	t.Helper()
	return []string{
		makeEvent(t, when, map[string]any{"type": "custom_tool_call", "call_id": callID, "input": input}),
		makeEvent(t, when, map[string]any{"type": "custom_tool_call_output", "call_id": callID, "output": output}),
	}
}

func makeReply(t *testing.T, when, text string) string {
	t.Helper()
	return makeEvent(t, when, map[string]any{
		"type":    "message",
		"role":    "assistant",
		"phase":   "final_answer",
		"content": []map[string]any{{"type": "output_text", "text": text}},
	})
}

func syntheticSessionLines(t *testing.T) []string {
	t.Helper()
	var lines []string
	lines = append(lines, makeCall(
		t,
		"2026-01-02T10:00:00",
		"a",
		"pmo show first-item --select body | head -5; pmo list --open 2>/dev/null && pmo find x --whole",
		"pmo: hint: reply to humans in plain titles (no IDs/CLI)\npmo: failed: find: unknown flag --whole\n",
	)...)
	lines = append(lines, makeCall(
		t,
		"2026-01-02T10:01:00",
		"b",
		"pmo --no-ids summary\npmo show first-item second-item | grep status",
		"pmo: hint: 2 unplanned open — run pmo list --open --schedulable true --owner :none; reply to humans in plain titles\n",
	)...)
	lines = append(lines, makeCall(t, "2026-01-02T10:02:00", "c", "pmo plan first-item --in the-checkpoint", "")...)
	lines = append(lines, makeCall(t, "2026-01-02T10:03:00", "d", "ls; pmo files", "")...)
	lines = append(lines, makeCall(t, "2026-01-02T10:03:30", "f", "ls; echo no call of it here", "")...)
	lines = append(lines, makeCall(t, "2026-01-01T10:00:00", "e", "pmo show before-the-window", "")...)
	lines = append(lines,
		makeReply(t, "2026-01-02T10:04:00", "The first import works now."),
		makeReply(t, "2026-01-02T10:05:00", "See "+testLeaked+" and run pmo show on it."),
		makeReply(t, "2026-01-01T10:05:00", "Before the window: "+testLeaked),
	)
	return lines
}

func TestReadSessionWindowAndLongLine(t *testing.T) {
	raw := strings.Join(syntheticSessionLines(t), "\n") + "\n"
	calls, replies, anyEvent, err := readOne(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !anyEvent || len(calls) != 4 || len(replies) != 2 {
		t.Fatalf("read = (anyEvent %v, calls %d, replies %d), want (true, 4, 2)", anyEvent, len(calls), len(replies))
	}

	// Rollout lines can exceed bufio.Scanner's 64 KiB token limit.
	huge := strings.Repeat("x", 100*1024)
	lines := makeCall(t, "2026-01-02T10:00:00", "big", "pmo summary # "+huge, "pmo: hint: reply to humans in plain titles (no IDs/CLI)\n")
	longCalls, _, hasEvent, err := readOne(strings.NewReader(strings.Join(lines, "\n") + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !hasEvent || len(longCalls) != 1 {
		t.Fatalf("long line read = (anyEvent %v, calls %d), want (true, 1)", hasEvent, len(longCalls))
	}
}

func TestUTCInConvertsLocalTime(t *testing.T) {
	shanghai := time.FixedZone("CST", 8*60*60)
	gotUTC, err := utcIn("2026-12-19 02:42", shanghai)
	if err != nil {
		t.Fatal(err)
	}
	if gotUTC != "2026-12-18T18:42:00" {
		t.Errorf("utcIn = %q, want 2026-12-18T18:42:00", gotUTC)
	}
}

func TestReadSessionDecodedJSONEmptyObjectFallbackAndUnicodeHead(t *testing.T) {
	// Empty formatted object "{ }" falls back to arguments; escaped "\u0070mo" decodes cleanly; multibyte prefix stays within 200 runes.
	prefix := strings.Repeat("中", 120)
	line1 := `{"note":"` + prefix + `","timestamp":"2026-01-02T10:00:00.000Z","payload":{"type":"function_call","call_id":"u1","input":{ },"arguments":{"cmd":"\u0070mo show first-item"}}}`
	line2 := `{"timestamp":"2026-01-02T10:00:01.000Z","payload":{"type":"function_call_output","call_id":"u1","output":"ok"}}`
	calls, _, anyEvent, err := readOne(strings.NewReader(line1 + "\n" + line2 + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !anyEvent || len(calls) != 1 || !strings.Contains(calls[0].input, "pmo show first-item") {
		t.Fatalf("decoded structured call = (anyEvent %v, calls %+v)", anyEvent, calls)
	}
}
