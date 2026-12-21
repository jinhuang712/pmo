package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jinhuang712/pmo/internal/engine"
)

const boneLineRunes = 100

// bonePart is the summary of one expandable part of an item under show --bone.
type bonePart struct {
	Bytes int    `json:"bytes"`
	Lines int    `json:"lines,omitempty"`
	Count int    `json:"count,omitempty"`
	First string `json:"first,omitempty"`
}

func (c *call) writeBone(items []*engine.Item, at string, o cutOptions) error {
	if c.json {
		return c.writeBoneJSON(items, at)
	}
	keep, err := c.selectShowKeys()
	if err != nil {
		return err
	}
	return c.printCut(o, func(k *cut) {
		c.writeBoneText(k, items, keep, at)
	})
}

func (c *call) writeBoneText(k *cut, items []*engine.Item, keep keySet, at string) {
	var shownParts []string
	for i, it := range items {
		k.mark(it.ID, it.Title, c.refs)
		if i > 0 {
			c.printf("\n")
		}
		shownParts = appendUnique(shownParts, c.printBoneItem(it, keep, at))
	}
	if len(shownParts) > 0 {
		c.printf("%s\n", c.boneFooter(shownParts))
	}
}

func appendUnique(dst, src []string) []string {
	for _, s := range src {
		if !slices.Contains(dst, s) {
			dst = append(dst, s)
		}
	}
	return dst
}

func (c *call) boneFooter(parts []string) string {
	list := strings.Join(parts, ", ")
	if c.refs.Hides() {
		return fmt.Sprintf("pmo: skeleton; repeat the same read without `--bone`, adding `--select <part> --whole` (%s) to read a part whole, or without `--bone` for all", list)
	}
	partCmd := c.argsWithFlags([]string{"bone", "page", "whole", "select"}, "--select <part>", "--whole")
	allCmd := c.argsWithFlags([]string{"bone", "page", "whole", "select"})
	return fmt.Sprintf("pmo: skeleton; read a part whole with `%s` (%s) or `%s` for all", partCmd, list, allCmd)
}

func (c *call) printBoneItem(it *engine.Item, keep keySet, at string) []string {
	c.printf("%s\n", engine.Cols(c.ref(it.ID), c.num(it.Number), it.Kind))
	parts := c.boneParts(it, at)
	var shown []string
	for _, f := range c.shownFields(it) {
		if f.value == "" || !keep.has(f.keys...) {
			continue
		}
		key := f.keys[0]
		if part, ok := parts[key]; ok {
			c.printf("%s%s\n", f.label, formatBoneLine(key, part))
			shown = append(shown, key)
			continue
		}
		c.printf("%s%s\n", f.label, f.value)
	}
	c.printSelectedExtraFields(it, keep)
	c.printFacts(it, keep)
	c.printParentLine(it, keep)
	shown = append(shown, c.printBoneSections(parts, keep)...)
	return shown
}

func (c *call) printBoneSections(parts map[string]bonePart, keep keySet) []string {
	sections := []struct {
		key   string
		label string
	}{
		{"children", "children: "},
		{"links", "links:    "},
		{"referred_by", "referred_by: "},
		{"context", "context:  "},
		{"body", "body:     "},
	}
	var shown []string
	for _, sec := range sections {
		part, ok := parts[sec.key]
		if !ok || !keep.has(sec.key) {
			continue
		}
		c.printf("%s%s\n", sec.label, formatBoneLine(sec.key, part))
		shown = append(shown, sec.key)
	}
	return shown
}

func formatBoneLine(key string, p bonePart) string {
	var head string
	switch key {
	case "files":
		head = fmt.Sprintf("%s (%s)", plural(p.Count, "file", "files"), size(p.Bytes))
	case "children", "links", "referred_by":
		head = fmt.Sprintf("%s (%s)", plural(p.Count, "item", "items"), size(p.Bytes))
	case "context", "body":
		head = fmt.Sprintf("%s (%s)", plural(p.Lines, "line", "lines"), size(p.Bytes))
	default:
		if p.Lines > 1 {
			head = fmt.Sprintf("%s (%s)", plural(p.Lines, "line", "lines"), size(p.Bytes))
		} else {
			head = size(p.Bytes)
		}
	}
	if p.First == "" {
		return head
	}
	return head + "  " + p.First
}

func (c *call) boneParts(it *engine.Item, at string) map[string]bonePart {
	parts := make(map[string]bonePart)
	if it.Proof != "" {
		parts["proof"] = textBonePart(it.Proof)
	}
	if it.Note != "" {
		parts["note"] = textBonePart(it.Note)
	}
	if len(it.Files) > 0 {
		rendered := filesWithRoles(it.Files, it.FileRoles)
		first := filesWithRoles(it.Files[:1], it.FileRoles)
		parts["files"] = bonePart{Bytes: len(rendered), Count: len(it.Files), First: previewLine(first)}
	}
	c.addRelationBoneParts(it, parts)
	if it.Context != nil {
		raw := strings.TrimPrefix(c.captureOutput(func() { c.printContext(it.ID, it.Context, at) }), "context:\n")
		parts["context"] = bonePart{Bytes: len(raw), Lines: countLines(raw), First: previewLine(firstContextLine(raw))}
	}
	if it.Body != "" {
		rendered := c.body(it.Body)
		parts["body"] = textBonePart(rendered)
	}
	return parts
}

func (c *call) addRelationBoneParts(it *engine.Item, parts map[string]bonePart) {
	if len(it.Children) > 0 {
		raw := c.captureOutput(func() { c.printRelations(it, keySet{"children"}) })
		body := strings.TrimPrefix(raw, "children:\n")
		parts["children"] = bonePart{Bytes: len(body), Count: len(it.Children), First: previewLine(firstNonEmptyLine(body))}
	}
	if len(it.Links) > 0 {
		raw := c.captureOutput(func() { c.printRelations(it, keySet{"links"}) })
		body := strings.TrimPrefix(raw, "links:\n")
		parts["links"] = bonePart{Bytes: len(body), Count: len(it.Links), First: previewLine(firstNonEmptyLine(body))}
	}
	if len(it.ReferredBy) > 0 {
		raw := c.captureOutput(func() { c.printRelations(it, keySet{"referred_by"}) })
		body := strings.TrimPrefix(raw, "referred by:\n")
		parts["referred_by"] = bonePart{Bytes: len(body), Count: len(it.ReferredBy), First: previewLine(firstNonEmptyLine(body))}
	}
}

func (c *call) captureOutput(fn func()) string {
	prev := c.env.Stdout
	var buf bytes.Buffer
	c.env.Stdout = &buf
	fn()
	c.env.Stdout = prev
	return buf.String()
}

func textBonePart(text string) bonePart {
	return bonePart{
		Bytes: len(text),
		Lines: countLines(text),
		First: previewLine(firstNonEmptyLine(text)),
	}
}

func countLines(s string) int {
	trimmed := strings.TrimSuffix(s, "\n")
	if trimmed == "" {
		return 0
	}
	return strings.Count(trimmed, "\n") + 1
}

func firstNonEmptyLine(s string) string {
	for line := range strings.SplitSeq(s, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// firstContextLine returns the first meaningful entry in rendered context, skipping empty "none" blocks when later blocks hold entries.
func firstContextLine(raw string) string {
	lines := strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
	fallback := ""
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if fallback == "" {
			fallback = trimmed
		}
		if strings.HasSuffix(trimmed, ": none") || strings.Contains(trimmed, ": none  ") {
			continue
		}
		if strings.HasSuffix(trimmed, ":") && i+1 < len(lines) {
			return trimmed + " " + strings.TrimSpace(lines[i+1])
		}
		return trimmed
	}
	return fallback
}

func previewLine(line string) string {
	line = strings.TrimSpace(line)
	if utf8.RuneCountInString(line) <= boneLineRunes {
		return line
	}
	cut := 0
	lastSpace := -1
	count := 0
	for idx, r := range line {
		if count == boneLineRunes {
			cut = idx
			break
		}
		if r == ' ' || r == '\t' {
			lastSpace = idx
		}
		count++
	}
	if lastSpace > cut/2 {
		cut = lastSpace
	}
	return strings.TrimSpace(line[:cut]) + "…"
}

func (c *call) writeBoneJSON(items []*engine.Item, at string) error {
	var raw []byte
	var err error
	if len(items) == 1 {
		raw, err = c.boneItemJSON(items[0], at)
	} else {
		raw, err = c.boneItemsJSON(items, at)
	}
	if err != nil {
		return err
	}
	if c.selectSet {
		raw, err = selectNested(raw, c.selected, jsonKeys(reflect.TypeFor[engine.Item]()), "")
		if err != nil {
			return err
		}
	}
	return c.writeJSONBytes(raw)
}

func (c *call) boneItemsJSON(items []*engine.Item, at string) ([]byte, error) {
	var out bytes.Buffer
	out.WriteByte('[')
	for i, it := range items {
		if i > 0 {
			out.WriteByte(',')
		}
		one, err := c.boneItemJSON(it, at)
		if err != nil {
			return nil, err
		}
		out.Write(one)
	}
	out.WriteByte(']')
	return out.Bytes(), nil
}

func (c *call) boneItemJSON(it *engine.Item, at string) ([]byte, error) {
	raw, err := json.Marshal(it)
	if err != nil {
		return nil, err
	}
	obj, ok := readObject(raw)
	if !ok {
		return raw, nil
	}
	parts := c.boneParts(it, at)
	for _, key := range []string{"children", "links", "referred_by"} {
		if _, exists := parts[key]; !exists {
			parts[key] = bonePart{}
		}
	}
	for key, part := range parts {
		if _, present := obj.vals[key]; !present {
			continue
		}
		encoded, err := json.Marshal(part)
		if err != nil {
			return nil, err
		}
		obj.vals[key] = encoded
	}
	var out bytes.Buffer
	if err := writeSelected(&out, obj, obj.keys, nil, ""); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
