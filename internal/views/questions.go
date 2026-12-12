package views

import (
	"fmt"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
)

// Question is something only the owner can settle, and the work that stands still until then.
type Question struct {
	ID       string   `json:"id"`
	Priority string   `json:"priority,omitempty"`
	Title    string   `json:"title"`
	Note     string   `json:"note,omitempty"`
	HoldsUp  []string `json:"holds_up"`
}

// questions lists what waits for the owner: an open question that holds up open work. One that is put aside does not
// wait, and one that is blocked itself cannot be answered yet. A question that holds up nothing can wait too, and so
// can one that holds up only what is still an idea on the road. The nearest work comes first.
func (s *summarizer) questions(rows []index.Row) []Question {
	var in []index.Row
	for _, r := range rows {
		if r.Class == s.p.AskClass && !s.p.IsClosed(r.Status) && !s.p.IsSide(r.Status) && !s.road.blocked(r.ID) && len(s.road.heldUp(r.ID)) > 0 {
			in = append(in, r)
		}
	}
	var out []Question
	for _, r := range s.nearFirst(in) {
		out = append(out, Question{ID: r.ID, Priority: r.Priority, Title: r.Title, Note: r.Note, HoldsUp: s.road.heldUp(r.ID)})
	}
	return out
}

func (sc Scope) writeQuestions(out *strings.Builder, r *Refs, f *Few) {
	if len(sc.Questions) == 0 {
		return
	}
	fmt.Fprintf(out, "  questions: %s up work:\n", plural(len(sc.Questions), "holds", "hold"))
	for _, q := range sc.Questions[:f.take(sc.groupName("questions"), len(sc.Questions))] {
		priority := q.Priority
		if priority == "" {
			priority = "-"
		}
		fmt.Fprintf(out, "    %s — holds up %s\n", Cols(r.ID(q.ID), priority, q.Title), r.List(q.HoldsUp))
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
