package engine

import (
	"bytes"
	"strconv"
	"strings"
)

// A doc ends with the version of pmo that wrote it, in a last line that is an HTML comment, as a skill does. Two
// people on a team may run two versions of pmo, and the git hooks write the docs with whichever is on the PATH: an
// older pmo would put back what a newer one took out, and the docs would swing to and fro at every merge. A pmo that
// finds a doc written by a newer one writes no doc and says so.
//
// The line changes only when the text of the doc changes, which writes the file anyway, so a release adds no write of
// its own. It is one line at the end of the file, where a merge of two branches meets it only when both changed the
// doc. pmo 0.1.10 and before write no such line and do not read it: they write the docs as they always did.
const (
	docMarkOpen  = "<!-- pmo-doc: "
	docMarkClose = " -->"
)

// stampDoc puts the version that writes a doc at its end. A version that is no release number, as in a build that
// says no version, is not written, since no other pmo could compare it.
func stampDoc(data []byte, version string) []byte {
	if _, ok := release(version); !ok {
		return data
	}
	return append(append(bytes.Clone(data), '\n'), docMarkOpen+version+docMarkClose+"\n"...)
}

// unstampDoc splits a doc into its text, as the renderer makes it, and the version that wrote it, or "".
func unstampDoc(data []byte) ([]byte, string) {
	body, last, ok := cutLastLine(data)
	if !ok {
		return data, ""
	}
	v, open := strings.CutPrefix(last, docMarkOpen)
	v, closed := strings.CutSuffix(v, docMarkClose)
	if !open || !closed || v == "" {
		return data, ""
	}
	return bytes.TrimSuffix(body, []byte("\n")), v
}

// cutLastLine splits off the last line of a text that ends with a newline.
func cutLastLine(data []byte) ([]byte, string, bool) {
	if !bytes.HasSuffix(data, []byte("\n")) {
		return nil, "", false
	}
	i := bytes.LastIndexByte(data[:len(data)-1], '\n')
	if i < 0 {
		return nil, "", false
	}
	return data[:i+1], string(data[i+1 : len(data)-1]), true
}

// release reads the release number X.Y.Z at the start of a version. What follows it, such as the mark of a build
// between releases, does not count: such a build writes the docs as the release it starts from.
func release(version string) ([3]int, bool) {
	var out [3]int
	core, _, _ := strings.Cut(strings.TrimPrefix(version, "v"), "-")
	core, _, _ = strings.Cut(core, "+")
	parts := strings.Split(core, ".")
	if len(parts) != len(out) {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// newerThan reports whether version a is a later release than b. Either one that is no release number is not.
func newerThan(a, b string) bool {
	x, okA := release(a)
	y, okB := release(b)
	if !okA || !okB {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}
