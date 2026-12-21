package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	localTimeLayout     = "2006-01-02 15:04"
	utcEventTimeLayout  = "2006-01-02T15:04:05"
	timestampSecondsLen = 19
	lineHeadRunes       = 200
)

type shellCall struct {
	input  string
	output string
}

type sessionEvent struct {
	Timestamp string       `json:"timestamp"`
	Payload   eventPayload `json:"payload"`
}

type eventPayload struct {
	Type      string          `json:"type"`
	CallID    string          `json:"call_id"`
	Input     json.RawMessage `json:"input"`
	Arguments json.RawMessage `json:"arguments"`
	Output    json.RawMessage `json:"output"`
	Role      string          `json:"role"`
	Phase     string          `json:"phase"`
	Content   json.RawMessage `json:"content"`
}

// utcIn converts a local "YYYY-MM-DD HH:MM" timestamp in loc to the UTC prefix written in session events.
func utcIn(local string, loc *time.Location) (string, error) {
	parsed, err := time.ParseInLocation(localTimeLayout, local, loc)
	if err != nil {
		return "", fmt.Errorf("invalid time %q (want YYYY-MM-DD HH:MM): %w", local, err)
	}
	return parsed.UTC().Format(utcEventTimeLayout), nil
}

type sessionReader struct {
	since    string
	until    string
	pending  map[string]string
	calls    []shellCall
	replies  []string
	anyEvent bool
}

func (sr *sessionReader) consume(line string) {
	if !strings.Contains(truncateRunes(line, lineHeadRunes), `"payload"`) {
		return
	}
	var ev sessionEvent
	if json.Unmarshal([]byte(line), &ev) != nil {
		return
	}
	ts := ev.Timestamp
	if len(ts) > timestampSecondsLen {
		ts = ts[:timestampSecondsLen]
	}
	p := ev.Payload
	if sr.since <= ts && ts <= sr.until {
		sr.anyEvent = true
		sr.recordInWindow(p)
	}
	if p.Type == "custom_tool_call_output" || p.Type == "function_call_output" {
		sr.recordToolOutput(p)
	}
}

func (sr *sessionReader) recordInWindow(p eventPayload) {
	switch p.Type {
	case "custom_tool_call", "function_call":
		text := firstTruthyText(p.Input, p.Arguments)
		if hasPMOMatch(looseRe, text) {
			sr.pending[p.CallID] = text
		}
	case "message":
		if p.Role == "assistant" && p.Phase == "final_answer" {
			sr.replies = append(sr.replies, extractReplyText(p.Content))
		}
	}
}

func (sr *sessionReader) recordToolOutput(p eventPayload) {
	text, ok := sr.pending[p.CallID]
	if !ok {
		return
	}
	delete(sr.pending, p.CallID)
	outText, _ := rawValueText(p.Output)
	sr.calls = append(sr.calls, shellCall{
		input:  text,
		output: strings.ReplaceAll(outText, `\n`, "\n"),
	})
}

// readSession parses one JSONL rollout file for pmo shell calls and final assistant replies within [since, until].
func readSession(r io.Reader, since, until string) ([]shellCall, []string, bool, error) {
	sr := sessionReader{
		since:   since,
		until:   until,
		pending: make(map[string]string),
	}
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, nil, false, err
		}
		if len(line) > 0 {
			sr.consume(line)
		}
		if errors.Is(err, io.EOF) {
			break
		}
	}
	return sr.calls, sr.replies, sr.anyEvent, nil
}

func firstTruthyText(values ...json.RawMessage) string {
	for _, raw := range values {
		if text, ok := rawValueText(raw); ok {
			return text
		}
	}
	return ""
}

func rawValueText(raw json.RawMessage) (string, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return "null", false
	}
	var decoded any
	if json.Unmarshal(trimmed, &decoded) != nil {
		return string(trimmed), true
	}
	if decoded == nil {
		return "null", false
	}
	if s, ok := decoded.(string); ok {
		return s, s != ""
	}
	return decodedJSONText(decoded, trimmed), isTruthyDecoded(decoded)
}

func decodedJSONText(decoded any, fallback []byte) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode(decoded) != nil {
		return string(fallback)
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

func isTruthyDecoded(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	default:
		return true
	}
}

func extractReplyText(raw json.RawMessage) string {
	var parts []json.RawMessage
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	texts := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := bytes.TrimSpace(part)
		if len(trimmed) == 0 || trimmed[0] != '{' {
			continue
		}
		var item struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(trimmed, &item) == nil {
			texts = append(texts, item.Text)
		}
	}
	return strings.Join(texts, " ")
}
