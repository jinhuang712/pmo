package render

import (
	"regexp"
	"slices"
	"strings"
)

// The block of .gitattributes that names every doc pmo writes.
const (
	BlockBegin = "# pmo: generated docs, do not edit this block"
	BlockEnd   = "# pmo: end"
	// DocDriver is the merge driver of a generated doc.
	DocDriver = "pmo-doc"
	// AttrsDriver is the merge driver of .gitattributes.
	AttrsDriver = "pmo-attrs"
	// AttrsLine marks .gitattributes to be merged with AttrsDriver.
	AttrsLine = ".gitattributes merge=" + AttrsDriver
)

var oldLineRe = regexp.MustCompile(`^("(?:[^"\\]|\\.)*"|\S+)\s+merge=` + DocDriver + `\s*$`)

// Pattern writes a path as the pattern of a line in .gitattributes: the
// characters that mean something in a pattern are escaped, and a path with a
// space or a quote is put in double quotes.
func Pattern(path string) string {
	var b strings.Builder
	for i, r := range path {
		if strings.ContainsRune(`\*?[`, r) || (i == 0 && (r == '#' || r == '!')) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	s := b.String()
	if !strings.ContainsAny(s, " \t\"") {
		return s
	}
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\t", `\t`)
	return `"` + s + `"`
}

// Unpattern is the inverse of Pattern.
func Unpattern(pat string) string {
	if strings.HasPrefix(pat, `"`) && strings.HasSuffix(pat, `"`) && len(pat) >= 2 {
		pat = unquote(pat[1 : len(pat)-1])
	}
	var b strings.Builder
	for i := 0; i < len(pat); i++ {
		if pat[i] == '\\' && i+1 < len(pat) {
			i++
		}
		b.WriteByte(pat[i])
	}
	return b.String()
}

func unquote(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 't':
				b.WriteByte('\t')
				continue
			case '\\', '"':
				// the escaped character itself
			default:
				b.WriteByte('\\')
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// split returns the lines of a file, without the final empty one.
func split(data string) []string {
	if data == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(data, "\n"), "\n")
}

// blockRange finds the lines of the block: the first index and the one after the last.
func blockRange(lines []string) (int, int, bool) {
	for i, l := range lines {
		if strings.TrimSpace(l) == BlockBegin {
			return i, blockEnd(lines, i+1), true
		}
	}
	return 0, 0, false
}

// blockEnd finds the line after the block that starts before from. A block that
// was cut short ends where its own lines end.
func blockEnd(lines []string, from int) int {
	for j := from; j < len(lines); j++ {
		t := strings.TrimSpace(lines[j])
		if t == BlockEnd {
			return j + 1
		}
		if t != "" && !oldLineRe.MatchString(lines[j]) {
			return j
		}
	}
	return len(lines)
}

// BlockDocs lists the docs that .gitattributes names: those in the block and
// those on lines of the old kind, one for each doc.
func BlockDocs(data []byte) []string {
	var out []string
	for _, l := range split(string(data)) {
		if m := oldLineRe.FindStringSubmatch(l); m != nil {
			out = append(out, Unpattern(m[1]))
		}
	}
	return out
}

// ApplyBlock gives the contents of .gitattributes with the block that names the
// docs. Lines outside the block are never changed, but the lines of the old
// kind, one for each doc, move into the block. With no doc there is no block.
func ApplyBlock(data []byte, docs []string) []byte {
	lines := split(string(data))
	at := len(lines)
	if from, to, ok := blockRange(lines); ok {
		lines = slices.Concat(lines[:from], lines[to:])
		at = from
	}
	var kept []string
	insertAt := at
	for i, l := range lines {
		if oldLineRe.MatchString(l) {
			if i < insertAt {
				at--
			}
			continue
		}
		kept = append(kept, l)
	}
	if len(docs) > 0 {
		sorted := slices.Clone(docs)
		slices.Sort(sorted)
		block := []string{BlockBegin}
		for _, d := range slices.Compact(sorted) {
			block = append(block, Pattern(d)+" merge="+DocDriver)
		}
		block = append(block, BlockEnd)
		kept = slices.Concat(kept[:at], block, kept[at:])
	}
	if len(kept) == 0 {
		return nil
	}
	return []byte(strings.Join(kept, "\n") + "\n")
}

// StripBlock removes the managed block of generated docs and any legacy pmo-doc lines from .gitattributes.
func StripBlock(data []byte) []byte { return ApplyBlock(data, nil) }

// MergeBlockDocs merges three sets of generated doc paths across branches, keeping docs kept by both sides or added by either.
func MergeBlockDocs(base, ours, theirs []string) []string {
	inBase, inOurs, inTheirs := pathSet(base), pathSet(ours), pathSet(theirs)
	var merged []string
	for d := range inOurs {
		if inTheirs[d] || !inBase[d] {
			merged = append(merged, d)
		}
	}
	for d := range inTheirs {
		if !inBase[d] && !inOurs[d] {
			merged = append(merged, d)
		}
	}
	slices.Sort(merged)
	return merged
}

func pathSet(list []string) map[string]bool {
	out := make(map[string]bool, len(list))
	for _, s := range list {
		out[s] = true
	}
	return out
}
