package store

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// isKey reports whether s is a key: lowercase letters and single hyphens between them.
func isKey(s string) bool {
	if s == "" || s[0] == '-' || s[len(s)-1] == '-' {
		return false
	}
	for i := range len(s) {
		switch c := s[i]; {
		case c >= 'a' && c <= 'z':
		case c == '-' && s[i-1] != '-':
		default:
			return false
		}
	}
	return true
}

// isRank reports whether s is a rank: digits and lowercase letters.
func isRank(s string) bool {
	for i := range len(s) {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'z') {
			return false
		}
	}
	return s != ""
}

// escapable reports whether a body line is "== " behind any number of backslashes, which is the line that
// is written with one more backslash, since an item starts at "== ".
func escapable(line string) bool {
	return strings.HasPrefix(strings.TrimLeft(line, `\`), "== ")
}

// escaped is escapable for a line that has at least one backslash, which is what a reader takes one off.
func escaped(line string) bool { return line != "" && line[0] == '\\' && escapable(line) }

// ErrVersion is returned for a file of a format version this reader does not know.
var ErrVersion = errors.New("unsupported format version")

// ParseError is a problem in a .pmo file, with the line it was found on.
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

// Parse reads a .pmo file in either form. The first bytes say which: a packed store starts with a zero byte, and a
// store in text form with "pmo ".
func Parse(data []byte) (*Model, error) {
	if IsPacked(data) {
		return parsePacked(data)
	}
	if !utf8.Valid(data) {
		return nil, &ParseError{1, "the file is not valid UTF-8"}
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return nil, &ParseError{1, "the file is empty; the first line must be \"pmo 1\" or \"pmo 2\""}
	}
	version, err := checkVersion(lines[0])
	if err != nil {
		return nil, err
	}
	p := &parser{m: New()}
	p.m.Version = version
	for i := 1; i < len(lines); i++ {
		if err := p.line(lines[i]); err != nil {
			return nil, &ParseError{i + 1, err.Error()}
		}
	}
	p.finish()
	return p.m, nil
}

// ParseBase reads the common ancestor of a merge, which may be empty or absent.
func ParseBase(data []byte) (*Model, error) {
	if !IsPacked(data) && strings.TrimSpace(string(data)) == "" {
		return New(), nil
	}
	return Parse(data)
}

// parser holds the state of one pass over the lines of a file.
type parser struct {
	m      *Model
	cur    *Item
	body   []string
	inBody bool
}

func (p *parser) finish() {
	if p.cur != nil {
		p.cur.Body = NormalizeBody(strings.Join(p.body, "\n"))
		p.cur.Was = sortedStrings(p.cur.Was)
		p.cur.Tags = sortedStrings(p.cur.Tags)
		p.cur.Scopes = sortedStrings(p.cur.Scopes)
		p.cur.On = sortedStrings(p.cur.On)
		p.cur.Files = sortedStrings(p.cur.Files)
		p.cur.Extra = sortedKVs(p.cur.Extra)
		p.cur.Links = sortedLinks(p.cur.Links)
	}
	p.cur, p.body, p.inBody = nil, nil, false
}

func (p *parser) startItem(line string) error {
	p.finish()
	id := strings.TrimSpace(line[len("== "):])
	if !ValidID(id) {
		return fmt.Errorf("%q is not a valid item ID: %s", id, IDRules)
	}
	if p.m.Exists(id) {
		return fmt.Errorf("item %s appears twice", id)
	}
	p.cur = &Item{ID: id}
	p.m.Items[id] = p.cur
	return nil
}

func (p *parser) line(line string) error {
	switch {
	case strings.HasPrefix(line, "== "):
		return p.startItem(line)
	case p.cur == nil && line == "":
		return nil
	case p.cur == nil && p.m.Version >= 2:
		return p.m.parseSetting(line)
	case p.cur == nil:
		return errors.New("text before the first item")
	case p.inBody:
		if escaped(line) {
			line = line[1:]
		}
		p.body = append(p.body, line)
		return nil
	case line == "":
		return nil
	case line == "---":
		p.inBody = true
		return nil
	}
	return parseField(p.cur, line, p.m.Version)
}

// checkVersion reads the version on the first line.
func checkVersion(first string) (int, error) {
	var v int
	if rest, ok := strings.CutPrefix(first, "pmo "); ok {
		if _, err := fmt.Sscanf(rest, "%d", &v); err == nil && fmt.Sprint(v) == strings.TrimSpace(rest) {
			if v >= FirstVersion && v <= FormatVersion {
				return v, nil
			}
			return 0, fmt.Errorf("%w %d (this pmo reads formats %d to %d)", ErrVersion, v, FirstVersion, FormatVersion)
		}
	}
	return 0, &ParseError{1, fmt.Sprintf("the first line must be \"pmo %d\" or \"pmo %d\", not %q", FirstVersion, FormatVersion, first)}
}

func parseField(it *Item, line string, version int) error {
	key, rest, ok := strings.Cut(line, ": ")
	if !ok {
		return fmt.Errorf("expected \"key: value\" or \"---\", found %q", line)
	}
	val := strings.TrimSpace(rest)
	if !isKey(key) {
		return fmt.Errorf("%q is not a valid key", key)
	}
	if val == "" {
		return fmt.Errorf("the value of %q is empty", key)
	}
	if err := checkItemKey(key, version); err != nil {
		return err
	}
	if dst := scalarOf(it, key); dst != nil {
		if err := checkScalar(key, val); err != nil {
			return err
		}
		if *dst != "" {
			return fmt.Errorf("key %q appears twice", key)
		}
		*dst = val
		return nil
	}
	return parseRepeated(it, key, val, version)
}

// checkScalar checks the keys whose values have a form of their own.
func checkScalar(key, val string) error {
	switch {
	case (key == "rank" || key == "step") && !isRank(val):
		return fmt.Errorf("%s %q holds more than digits and lowercase letters", key, val)
	case key == "path" && !ValidPath(val):
		return fmt.Errorf("path %q: %s", val, PathRules)
	}
	return nil
}

// scalarOf is the field of an item that holds the single value of a key, or nil for any other key.
func scalarOf(it *Item, key string) *string {
	switch key {
	case "kind":
		return &it.Kind
	case "title":
		return &it.Title
	case "summary":
		return &it.Summary
	case "status":
		return &it.Status
	case "from":
		return &it.From
	case "proof":
		return &it.Proof
	case "note":
		return &it.Note
	case "priority":
		return &it.Priority
	case "class":
		return &it.Class
	case "effort":
		return &it.Effort
	case "target":
		return &it.Target
	case "value":
		return &it.Value
	case "result":
		return &it.Result
	case "parent":
		return &it.Parent
	case "rank":
		return &it.Rank
	case "step":
		return &it.Step
	case "path":
		return &it.Path
	}
	return nil
}

// parseRepeated reads a key that may appear many times: was, tag, file, link, or one the reader does not know.
func parseRepeated(it *Item, key, val string, version int) error {
	switch key {
	case "was":
		if !ValidID(val) {
			return fmt.Errorf("a former ID must be an ID: %s", IDRules)
		}
		it.Was = append(it.Was, val)
	case "tag":
		if !ValidID(val) {
			return fmt.Errorf("a tag must follow the rules of an ID: %s", IDRules)
		}
		it.Tags = append(it.Tags, val)
	case "scope":
		clean, ok := CleanPath(val)
		if !ok {
			return fmt.Errorf("scope %q: %s", val, PathRules)
		}
		it.Scopes = append(it.Scopes, clean)
	case "on":
		if !ValidID(val) {
			return fmt.Errorf("on %q must follow the rules of an ID: %s", val, IDRules)
		}
		it.On = append(it.On, val)
	case "file":
		if !ValidPath(val) {
			return fmt.Errorf("file %q: %s", val, PathRules)
		}
		it.Files = append(it.Files, val)
	case "link":
		return parseLink(it, val, version)
	default:
		it.Extra = append(it.Extra, KV{key, val})
	}
	return nil
}

// Bytes writes the model in the canonical text form of the format, in the version the store has, whatever form the
// store has in its file. File gives the bytes of the file.
func (m *Model) Bytes() []byte {
	var b bytes.Buffer
	version := max(m.Version, FirstVersion)
	fmt.Fprintf(&b, "pmo %d\n", version)
	if version >= 2 {
		for _, kv := range sortedSettings(m.Settings) {
			b.WriteString("\n" + kv.Key + ": " + kv.Value + "\n")
		}
	}
	for _, id := range m.IDs() {
		writeItem(&b, m.Items[id], version)
	}
	return b.Bytes()
}

func writeItem(b *bytes.Buffer, it *Item, version int) {
	b.WriteString("\n== " + it.ID + "\n")
	b.WriteString(strings.Join(fieldLines(it, version), "\n\n"))
	b.WriteString("\n")
	body := NormalizeBody(it.Body)
	if body == "" {
		return
	}
	b.WriteString("\n---\n")
	for line := range strings.SplitSeq(body, "\n") {
		if escapable(line) {
			line = "\\" + line
		}
		b.WriteString(line + "\n")
	}
}

// fieldLines lists the fields of an item in the order of the format. An item of version 2 has no step.
func fieldLines(it *Item, version int) []string {
	var fields []string
	add := func(k, v string) {
		if v != "" {
			fields = append(fields, k+": "+v)
		}
	}
	add("kind", it.Kind)
	add("title", it.Title)
	add("summary", it.Summary)
	add("status", it.Status)
	add("from", it.From)
	add("proof", it.Proof)
	add("note", it.Note)
	add("priority", it.Priority)
	add("class", it.Class)
	add("effort", it.Effort)
	add("target", it.Target)
	add("value", it.Value)
	add("result", it.Result)
	add("parent", it.Parent)
	add("rank", it.Rank)
	if version < 2 {
		add("step", it.Step)
	}
	add("path", it.Path)
	for _, w := range sortedStrings(it.Was) {
		add("was", w)
	}
	for _, t := range sortedStrings(it.Tags) {
		add("tag", t)
	}
	for _, s := range sortedStrings(it.Scopes) {
		add("scope", s)
	}
	for _, o := range sortedStrings(it.On) {
		add("on", o)
	}
	for _, f := range sortedStrings(it.Files) {
		add("file", f)
	}
	for _, kv := range sortedKVs(it.Extra) {
		add(kv.Key, kv.Value)
	}
	for _, l := range sortedLinks(it.Links) {
		fields = append(fields, linkLine(it, l, version))
	}
	return fields
}

// ItemText is the text of one item as a store of the version writes it, from its line "== <id>" to its end.
func ItemText(it *Item, version int) string {
	var b bytes.Buffer
	writeItem(&b, it, version)
	return b.String()
}
