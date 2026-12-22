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
	Type      string       `json:"type"`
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
	Folder    string          `json:"cwd"`
	Info      struct {
		Total codexUsage `json:"total_token_usage"`
		Last  codexUsage `json:"last_token_usage"`
	} `json:"info"`
}

type codexUsage struct {
	Input float64 `json:"input_tokens"`
}

// utcIn converts a local "YYYY-MM-DD HH:MM" timestamp in loc to the UTC prefix written in session events.
func utcIn(local string, loc *time.Location) (string, error) {
	parsed, err := time.ParseInLocation(localTimeLayout, local, loc)
	if err != nil {
		return "", fmt.Errorf("invalid time %q (want YYYY-MM-DD HH:MM): %w", local, err)
	}
	return parsed.UTC().Format(utcEventTimeLayout), nil
}

// sessionReader reads the sessions of one run, one file after the other.
type sessionReader struct {
	since string
	until string
	// seen holds the calls and replies already taken from any file of Claude Code.
	seen    map[string]bool
	pending map[string]string
	got     sessionRead
	// meters follow the context of the session, and of the subagents that a file of Claude Code may hold with it.
	meters map[bool]*contextMeter
	// codexTotal is the usage that the last line of Codex on it told. The same usage can be told twice.
	codexTotal float64
	// codexRead is what the context held of pmo when Codex last answered. Its usage is told after the output of the
	// calls in that answer, which it did not read yet.
	codexRead pmoText
}

// sessionRead is what one file holds of the window: its shell calls of pmo and its final replies to a person.
type sessionRead struct {
	calls    []shellCall
	replies  []string
	anyEvent bool
	context  contextRead
	folder   string // where the session began to work
}

func newSessionReader(since, until string) *sessionReader {
	return &sessionReader{since: since, until: until, seen: make(map[string]bool)}
}

func (sr *sessionReader) inWindow(timestamp string) bool {
	ts := timestamp[:min(len(timestamp), timestampSecondsLen)]
	return sr.since <= ts && ts <= sr.until
}

// consume reads a line of Codex, which holds a payload, or else of Claude Code.
func (sr *sessionReader) consume(line string) {
	if strings.Contains(truncateRunes(line, lineHeadRunes), `"payload"`) {
		sr.consumeCodex(line)
		return
	}
	sr.consumeClaude(line)
}

func (sr *sessionReader) consumeCodex(line string) {
	var ev sessionEvent
	if json.Unmarshal([]byte(line), &ev) != nil {
		return
	}
	p := ev.Payload
	if sr.inWindow(ev.Timestamp) {
		sr.got.anyEvent = true
		sr.recordInWindow(p)
	}
	sr.beganIn(p.Folder)
	sr.meterCodex(ev)
	if p.Type == "custom_tool_call_output" || p.Type == "function_call_output" {
		outText, _ := rawValueText(p.Output)
		sr.answer(p.CallID, strings.ReplaceAll(outText, `\n`, "\n"))
	}
}

// meterCodex follows the context through a line of Codex, also before the window, since what came then may still
// stand in it.
func (sr *sessionReader) meterCodex(ev sessionEvent) {
	m, p := sr.meters[false], ev.Payload
	switch {
	case ev.Type == "compacted":
		m.compacted()
	case p.Type == "custom_tool_call" || p.Type == "function_call":
		sr.codexRead = m.held
		m.call(p.CallID, firstTruthyText(p.Input, p.Arguments))
	case p.Type == "message" && p.Role == claudeAssistant:
		sr.codexRead = m.held
	case p.Type == "custom_tool_call_output" || p.Type == "function_call_output":
		sr.takeIn(m.answer(p.CallID, outputText(p.Output)), ev.Timestamp, "output "+p.CallID)
	case p.Type == "token_count" && p.Info.Total.Input != sr.codexTotal:
		sr.codexTotal = p.Info.Total.Input
		if sr.inWindow(ev.Timestamp) {
			sr.got.context.response(p.Info.Last.Input, sr.codexRead)
		}
	}
}

// takeIn counts a text of pmo that came in the window and that no file told before under the same key.
func (sr *sessionReader) takeIn(added pmoText, when, key string) {
	if added.most > 0 && sr.inWindow(when) && sr.first(key) {
		sr.got.context.taken = sr.got.context.taken.plus(added)
	}
}

func (sr *sessionReader) beganIn(folder string) {
	if sr.got.folder == "" {
		sr.got.folder = folder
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
			sr.got.replies = append(sr.got.replies, extractReplyText(p.Content))
		}
	}
}

// answer joins the output of a tool to the call that asked for it.
func (sr *sessionReader) answer(callID, output string) {
	input, ok := sr.pending[callID]
	if !ok {
		return
	}
	delete(sr.pending, callID)
	sr.got.calls = append(sr.got.calls, shellCall{input: input, output: output})
}

// read parses one JSONL session file for pmo shell calls and final assistant replies within the window.
func (sr *sessionReader) read(r io.Reader) (sessionRead, error) {
	sr.pending, sr.got, sr.codexTotal, sr.codexRead = make(map[string]string), sessionRead{}, 0, pmoText{}
	sr.meters = map[bool]*contextMeter{false: newContextMeter(), true: newContextMeter()}
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return sessionRead{}, err
		}
		if len(line) > 0 {
			sr.consume(line)
		}
		if errors.Is(err, io.EOF) {
			break
		}
	}
	return sr.got, nil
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
