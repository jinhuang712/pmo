package views

import (
	"cmp"
	"fmt"
	"strings"
	"time"
)

// Text formats the inbox for human/agent review, omitting empty sections.
func (ib *Inbox) Text(r *Refs) string { return ib.TextFew(r, nil) }

// TextFew is Text with at most f.N items of each group, the newest of a group whose items have a time; f keeps what was
// left out.
func (ib *Inbox) TextFew(r *Refs, f *Few) string {
	if ib.Activity == nil && len(ib.Questions)+len(ib.Halted)+len(ib.MissedEvals)+len(ib.Building)+len(ib.Claimed)+len(ib.Noted)+ib.UnplannedTotal+len(ib.Recent) == 0 {
		return "nothing needs attention\n"
	}
	var out strings.Builder
	if ib.Activity != nil {
		if s := ib.Activity.String(); s != "" {
			fmt.Fprintf(&out, "activity: %s\n", s)
		}
	}
	writeInboxQuestions(&out, ib.Questions, r, f)
	for _, sec := range []inboxSection{
		{heading: "halted", items: ib.Halted, age: ib.HaltedAge, showSince: true},
		{heading: "missed evals", items: ib.MissedEvals},
		{heading: "building", items: ib.Building, age: ib.BuildingAge, showSince: true},
		{heading: "claimed", items: ib.Claimed, age: ib.ClaimedAge, showSince: true},
		{heading: "noted", items: ib.Noted},
		{heading: "unplanned", items: ib.Unplanned},
	} {
		writeInboxSection(&out, sec, r, f)
	}
	writeInboxRecent(&out, ib.Since, ib.Recent, r, f)
	return out.String()
}

type inboxSection struct {
	heading   string
	items     []InboxItem
	age       *AgeBuckets
	showSince bool
}

func writeInboxQuestions(out *strings.Builder, qs []Question, r *Refs, f *Few) {
	if len(qs) == 0 {
		return
	}
	fmt.Fprintf(out, "questions (%d):\n", len(qs))
	for _, q := range qs[:f.take("questions", len(qs))] {
		fmt.Fprintf(out, "  %s — holds up %s\n", Cols(r.ID(q.ID), cmp.Or(q.Priority, "-"), q.Title), r.List(q.HoldsUp))
		if q.Note != "" {
			fmt.Fprintf(out, "    note: %s\n", q.Note)
		}
	}
}

func writeInboxSection(out *strings.Builder, sec inboxSection, r *Refs, f *Few) {
	if len(sec.items) == 0 {
		return
	}
	writeInboxHeading(out, sec)
	for _, it := range leading(f, sec.heading, sec.items) {
		since := ""
		if sec.showSince {
			since = sinceText(it)
		}
		fmt.Fprintf(out, "  %s%s\n", Cols(r.ID(it.ID), cmp.Or(it.Priority, "-"), cmp.Or(it.Status, "-"), it.Kind, it.Title), since)
		if it.Note != "" {
			fmt.Fprintf(out, "    note: %s\n", it.Note)
		}
	}
}

// sinceText says since when an item has stood in its stage.
func sinceText(it InboxItem) string {
	switch {
	case it.SinceFirstCommit:
		return "  (since the first commit)"
	case it.ChangedAt > 0:
		return fmt.Sprintf("  (since %s)", time.Unix(it.ChangedAt, 0).UTC().Format("2006-01-02"))
	}
	return ""
}

func writeInboxHeading(out *strings.Builder, sec inboxSection) {
	if sec.age != nil {
		if s := sec.age.String(); s != "" {
			fmt.Fprintf(out, "%s (%d: %s):\n", sec.heading, len(sec.items), s)
			return
		}
	}
	fmt.Fprintf(out, "%s (%d):\n", sec.heading, len(sec.items))
}

func writeInboxRecent(out *strings.Builder, since string, recent []RecentItem, r *Refs, f *Few) {
	if len(recent) == 0 {
		return
	}
	if since != "" {
		fmt.Fprintf(out, "recent (%s, %d):\n", since, len(recent))
	} else {
		fmt.Fprintf(out, "recent (%d):\n", len(recent))
	}
	for _, it := range recent[:f.take("recent", len(recent))] { // the newest first
		when := time.Unix(it.At, 0).UTC().Format("2006-01-02")
		fmt.Fprintf(out, "  %s (%s %s)\n", Cols(r.ID(it.ID), cmp.Or(it.Status, "-"), it.Kind, it.Title), it.Event, when)
	}
}
