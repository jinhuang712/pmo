package merge

import (
	"fmt"
	"strings"
)

// Hunk is one place in a body where both sides changed the same lines: the lines the sides started from and the
// lines of each side.
type Hunk struct {
	Base   []string `json:"base"`
	Ours   []string `json:"ours"`
	Theirs []string `json:"theirs"`
}

// Hunks lists the places where two bodies conflict, with the lines of the body both started from. Where the
// bodies do not conflict it gives none.
func Hunks(b, o, t string) ([]Hunk, error) {
	out, conflict, err := mergeFiles([]byte(lines(b)), []byte(lines(o)), []byte(lines(t)), withBase)
	if err != nil || !conflict {
		return nil, err
	}
	return parseHunks(string(out))
}

// parseHunks reads the conflicts from the text that git merge-file --diff3 wrote.
func parseHunks(text string) ([]Hunk, error) {
	var hunks []Hunk
	var cur *Hunk
	var part *[]string
	for line := range strings.SplitSeq(text, "\n") {
		switch {
		case strings.HasPrefix(line, "<<<<<<< ours"):
			hunks = append(hunks, Hunk{})
			cur = &hunks[len(hunks)-1]
			part = &cur.Ours
		case cur != nil && strings.HasPrefix(line, "||||||| base"):
			part = &cur.Base
		case cur != nil && line == "=======":
			part = &cur.Theirs
		case cur != nil && strings.HasPrefix(line, ">>>>>>> theirs"):
			cur, part = nil, nil
		case part != nil:
			*part = append(*part, line)
		}
	}
	if cur != nil {
		return nil, fmt.Errorf("git merge-file: a conflict that does not end")
	}
	return hunks, nil
}
