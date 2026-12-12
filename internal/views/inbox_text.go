package views

import (
	"cmp"
	"fmt"
	"strings"
	"time"
)

// Text formats the inbox for human/agent review, omitting empty sections.
func (ib *Inbox) Text(r *Refs) string {
	if ib.Activity == nil && len(ib.Questions)+len(ib.Halted)+len(ib.MissedEvals)+len(ib.Building)+len(ib.Claimed)+len(ib.Noted)+ib.UnplannedTotal+len(ib.Recent) == 0 {
		return "nothing needs attention\n"
	}
	var out strings.Builder
	if ib.Activity != nil {
		if s := ib.Activity.String(); s != "" {
			fmt.Fprintf(&out, "activity: %s\n", s)
		}
	}
	writeInboxQuestions(&out, ib.Questions, r)
	writeInboxSection(&out, inboxSection{heading: "halted", items: ib.Halted, total: len(ib.Halted), age: ib.HaltedAge, showSince: true}, r)
	writeInboxSection(&out, inboxSection{heading: "missed evals", items: ib.MissedEvals, total: len(ib.MissedEvals)}, r)
	writeInboxSection(&out, inboxSection{heading: "building", items: ib.Building, total: len(ib.Building), age: ib.BuildingAge, showSince: true}, r)
	writeInboxSection(&out, inboxSection{heading: "claimed", items: ib.Claimed, total: len(ib.Claimed), age: ib.ClaimedAge, showSince: true}, r)
	writeInboxSection(&out, inboxSection{heading: "noted", items: ib.Noted, total: len(ib.Noted)}, r)
	writeInboxSection(&out, inboxSection{heading: "unplanned", items: ib.Unplanned, total: ib.UnplannedTotal, capN: inboxListLimit, moreCmd: "run pmo list --unplanned --open"}, r)
	writeInboxRecent(&out, ib.Since, ib.Recent, r)
	return out.String()
}

type inboxSection struct {
	heading   string
	items     []InboxItem
	total     int
	capN      int
	moreCmd   string
	age       *AgeBuckets
	showSince bool
}

func writeInboxQuestions(out *strings.Builder, qs []Question, r *Refs) {
	if len(qs) == 0 {
		return
	}
	fmt.Fprintf(out, "questions (%d):\n", len(qs))
	for _, q := range qs {
		fmt.Fprintf(out, "  %s — holds up %s\n", Cols(r.ID(q.ID), cmp.Or(q.Priority, "-"), q.Title), r.List(q.HoldsUp))
		if q.Note != "" {
			fmt.Fprintf(out, "    note: %s\n", q.Note)
		}
	}
}

func writeInboxSection(out *strings.Builder, sec inboxSection, r *Refs) {
	if sec.total == 0 {
		return
	}
	writeInboxHeading(out, sec)
	shown := sec.items
	if sec.capN > 0 && len(shown) > sec.capN {
		shown = shown[:sec.capN]
	}
	for _, it := range shown {
		since := ""
		if sec.showSince {
			since = sinceText(it)
		}
		fmt.Fprintf(out, "  %s%s\n", Cols(r.ID(it.ID), cmp.Or(it.Priority, "-"), cmp.Or(it.Status, "-"), it.Kind, it.Title), since)
		if it.Note != "" {
			fmt.Fprintf(out, "    note: %s\n", it.Note)
		}
	}
	if sec.capN > 0 && sec.total > len(shown) {
		fmt.Fprintf(out, "  ... and %d more (%s)\n", sec.total-len(shown), sec.moreCmd)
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
			fmt.Fprintf(out, "%s (%d: %s):\n", sec.heading, sec.total, s)
			return
		}
	}
	fmt.Fprintf(out, "%s (%d):\n", sec.heading, sec.total)
}

func writeInboxRecent(out *strings.Builder, since string, recent []RecentItem, r *Refs) {
	if len(recent) == 0 {
		return
	}
	shown := recent
	if len(shown) > inboxRecentCap {
		shown = shown[:inboxRecentCap]
	}
	switch {
	case since != "":
		fmt.Fprintf(out, "recent (%s, %d):\n", since, len(recent))
	case len(recent) > len(shown):
		fmt.Fprintf(out, "recent (showing %d of %d):\n", len(shown), len(recent))
	default:
		fmt.Fprintf(out, "recent (%d):\n", len(recent))
	}
	for _, it := range shown {
		when := time.Unix(it.At, 0).UTC().Format("2006-01-02")
		fmt.Fprintf(out, "  %s (%s %s)\n", Cols(r.ID(it.ID), cmp.Or(it.Status, "-"), it.Kind, it.Title), it.Event, when)
	}
	if len(recent) > len(shown) {
		fmt.Fprintf(out, "  ... and %d more (use --since to filter)\n", len(recent)-len(shown))
	}
}
