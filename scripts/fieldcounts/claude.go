package main

import (
	"encoding/json"
	"strings"
)

// claudeEvent is a line of a Claude Code session. A line of another type, such as the copy of a request, repeats what
// an assistant or a user line says, and is left out.
type claudeEvent struct {
	Type        string `json:"type"`
	Timestamp   string `json:"timestamp"`
	IsSidechain bool   `json:"isSidechain"`
	Message     struct {
		ID         string          `json:"id"`
		StopReason string          `json:"stop_reason"`
		Content    json.RawMessage `json:"content"`
	} `json:"message"`
}

type claudeBlock struct {
	Type  string `json:"type"`
	Text  string `json:"text"`
	ID    string `json:"id"`
	Input struct {
		Command string `json:"command"`
	} `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
}

const (
	claudeAssistant = "assistant"
	claudeUser      = "user"
	claudeEndTurn   = "end_turn"
)

func (sr *sessionReader) consumeClaude(line string) {
	var ev claudeEvent
	if json.Unmarshal([]byte(line), &ev) != nil || (ev.Type != claudeAssistant && ev.Type != claudeUser) {
		return
	}
	var blocks []claudeBlock
	if json.Unmarshal(ev.Message.Content, &blocks) != nil {
		blocks = nil // a message that is one string is what a person wrote
	}
	if sr.inWindow(ev.Timestamp) {
		sr.got.anyEvent = true
		for _, b := range blocks {
			sr.recordClaudeBlock(ev, b)
		}
	}
	for _, b := range blocks {
		if b.Type == "tool_result" {
			sr.answer(b.ToolUseID, claudeOutput(b.Content))
		}
	}
}

func (sr *sessionReader) recordClaudeBlock(ev claudeEvent, b claudeBlock) {
	switch b.Type {
	case "tool_use":
		if hasPMOMatch(looseRe, b.Input.Command) && sr.first(b.ID) {
			sr.pending[b.ID] = b.Input.Command
		}
	case "text":
		if ev.endsTurnForPerson() && sr.first(ev.Message.ID+b.Text) {
			sr.got.replies = append(sr.got.replies, b.Text)
		}
	}
}

// endsTurnForPerson says whether the text of a line is a reply to a person: the last text of a turn is, unless a
// subagent wrote it for the agent that called it.
func (ev claudeEvent) endsTurnForPerson() bool {
	return !ev.IsSidechain && ev.Message.StopReason == claudeEndTurn
}

// first says whether the key is new to this run. A session that is resumed or forked starts with a copy of the one
// before it, so the same call stands in several files.
func (sr *sessionReader) first(key string) bool {
	if sr.seen[key] {
		return false
	}
	sr.seen[key] = true
	return true
}

// claudeOutput is the text of a tool result, which is a string or a list of blocks.
func claudeOutput(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var blocks []claudeBlock
	if json.Unmarshal(raw, &blocks) != nil {
		return ""
	}
	texts := make([]string, len(blocks))
	for i, b := range blocks {
		texts[i] = b.Text
	}
	return strings.Join(texts, "\n")
}
