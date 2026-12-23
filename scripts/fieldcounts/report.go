package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
)

const (
	defaultTop   = 5
	topNoCommand = 10
	topFailures  = 25
	topHints     = 12
	percentScale = 100
)

type countRow struct {
	name  string
	count int
}

func topCounts(m map[string]int, limit int) []countRow {
	rows := make([]countRow, 0, len(m))
	for name, count := range m {
		rows = append(rows, countRow{name: name, count: count})
	}
	slices.SortFunc(rows, func(a, b countRow) int {
		if d := cmp.Compare(b.count, a.count); d != 0 {
			return d
		}
		return cmp.Compare(a.name, b.name)
	})
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	return rows
}

func topSessionReads(m map[sessionItem]int, limit int) []countRow {
	type entry struct {
		key   sessionItem
		count int
	}
	entries := make([]entry, 0, len(m))
	for k, c := range m {
		entries = append(entries, entry{key: k, count: c})
	}
	slices.SortFunc(entries, func(a, b entry) int {
		if d := cmp.Compare(b.count, a.count); d != 0 {
			return d
		}
		if d := cmp.Compare(a.key.item, b.key.item); d != 0 {
			return d
		}
		return cmp.Compare(a.key.session, b.key.session)
	})
	if limit >= 0 && len(entries) > limit {
		entries = entries[:limit]
	}
	rows := make([]countRow, len(entries))
	for i, e := range entries {
		rows[i] = countRow{name: e.key.item, count: e.count}
	}
	return rows
}

func sumCounts(m map[string]int) int {
	total := 0
	for _, count := range m {
		total += count
	}
	return total
}

func formatTable(title string, rows []countRow, total int) []string {
	lines := make([]string, 0, len(rows)+2)
	lines = append(lines, "", title)
	for _, row := range rows {
		share := ""
		if total > 0 {
			share = fmt.Sprintf("  %3d%%", percent(row.count, total))
		}
		lines = append(lines, fmt.Sprintf("  %6d%s  %s", row.count, share, row.name))
	}
	return lines
}

// formatAgain gives, for each way of reading, how many of its reads were followed by another of the same item. The
// share is of the reads of that way, so that a way that cuts the output can be held against one that does not.
func formatAgain(t *tally) []string {
	lines := []string{"", fmt.Sprintf("of those that name their item, read again within the next %d shell calls with no write of it between", nextCallsWindow)}
	for _, row := range topCounts(t.named, 0) {
		lines = append(lines, fmt.Sprintf("  %6d of %6d  %3d%%  %s", t.again[row.name], row.count, percent(t.again[row.name], row.count), row.name))
	}
	return lines
}

func percent(count, total int) int {
	return int(math.RoundToEven(percentScale * float64(count) / float64(total)))
}

// formatReport renders every table of the field-use count run.
func formatReport(t *tally, idCount, top int) string {
	total := sumCounts(t.command)
	show := sumCounts(t.reads)
	var lines []string
	lines = append(lines, fmt.Sprintf("sessions %d, with pmo %d; shell calls with pmo %d; calls of pmo %d", t.sessions, t.withPMO, t.shell, total))
	lines = append(lines, formatShare(t.contexts)...)
	lines = append(lines, formatTable("calls by command", topCounts(t.command, 0), total)...)
	lines = append(lines, formatTable("words after pmo that are no command", topCounts(t.noCommand, topNoCommand), 0)...)
	lines = append(lines, formatTable("items added by kind", topCounts(t.added, 0), 0)...)
	lines = append(lines, "", fmt.Sprintf("failed: %d lines in %d of %d shell calls", t.failedLines, t.failedCalls, t.shell))
	lines = append(lines, formatTable("failures", topCounts(t.failure, topFailures), 0)...)
	lines = append(lines, formatTable(fmt.Sprintf("how one item was read (%d reads)", show), topCounts(t.reads, 0), show)...)
	lines = append(lines, formatTable("what was asked for and how it was read", topCounts(t.asked, 0), show)...)
	lines = append(lines, formatAgain(t)...)
	lines = append(lines, formatTable("the items read most in one session", topSessionReads(t.readOf, top), 0)...)
	lines = append(lines, "", fmt.Sprintf("hint lines %d, with the cue %d, the cue alone %d; note lines with the cue %d", t.hints, t.withCue, t.cueAlone, t.cueNotes))
	lines = append(lines, formatTable("hints", topCounts(t.hint, topHints), t.hints)...)
	lines = append(lines, "", fmt.Sprintf("of %d calls: stderr thrown away in %d, --no-ids in %d", t.calls, t.thrown, t.plain))
	lines = append(lines, "", fmt.Sprintf("a hint, and the act it asks for within the next %d shell calls of the session", nextCallsWindow))
	for _, rule := range followedRules {
		lines = append(lines, fmt.Sprintf("  %6d  %6d  %s", t.seen[rule.key], t.acted[rule.key], rule.key))
	}
	lines = append(lines, "", fmt.Sprintf("replies to a person %d; with an ID of %d looked for: %d; with a pmo command: %d", t.replies, idCount, t.leaks, t.commandsShown))
	return strings.Join(lines, "\n") + "\n"
}
