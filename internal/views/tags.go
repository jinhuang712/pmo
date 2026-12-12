package views

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// TagOpts configures MakeTagInventory.
type TagOpts struct {
	Kinds     []string
	In        string
	Open      bool
	AuditOnly bool
}

// TagEntry describes one tag's usage and potential taxonomy drift signals.
type TagEntry struct {
	Tag     string         `json:"tag"`
	Total   int            `json:"total"`
	ByKind  map[string]int `json:"by_kind"`
	Overlap []string       `json:"overlap,omitempty"`
	Near    []string       `json:"near,omitempty"`
}

// TagAudit summarizes store-level tag hygiene signals across the inspected scope.
type TagAudit struct {
	Distinct     int `json:"distinct"`
	SingleUse    int `json:"single_use"`
	NearPairs    int `json:"near_pairs"`
	OverlapCount int `json:"overlap_count"`
	UntaggedOpen int `json:"untagged_open"`
}

// TagInventory holds per-tag counts and audit signals for pmo tags.
type TagInventory struct {
	Tags      []TagEntry `json:"tags"`
	Audit     TagAudit   `json:"audit"`
	AuditOnly bool       `json:"-"`
}

// MakeTagInventory aggregates tag counts by kind, built-in field overlaps, near-duplicate pairs, and untagged open work.
func MakeTagInventory(x *index.Index, p *preset.Preset, opts TagOpts) (*TagInventory, error) {
	allRows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	rows, err := x.List(index.Filter{Kinds: opts.Kinds, In: opts.In})
	if err != nil {
		return nil, err
	}
	if opts.Open {
		rows = filterOpenRows(p, rows)
	}
	total, byKind, untagged := collectTagStats(p, rows, featureGroups(p, allRows))
	entries := buildTagEntries(total, byKind, presetTagVocab(p))
	nearPairs := markNearTags(entries)
	audit := buildTagAudit(entries, nearPairs, untagged)
	if opts.AuditOnly {
		entries = filterAuditEntries(entries)
	}
	return &TagInventory{Tags: entries, Audit: audit, AuditOnly: opts.AuditOnly}, nil
}

func filterOpenRows(p *preset.Preset, rows []index.Row) []index.Row {
	var out []index.Row
	for _, r := range rows {
		if r.Status != "" && !p.IsClosed(r.Status) {
			out = append(out, r)
		}
	}
	return out
}

func collectTagStats(p *preset.Preset, rows []index.Row, groups map[string]bool) (map[string]int, map[string]map[string]int, int) {
	total := map[string]int{}
	byKind := map[string]map[string]int{}
	work := p.WorkKinds()
	untagged := 0
	for _, r := range rows {
		if slices.Contains(work, r.Kind) && !groups[r.ID] && !p.IsClosed(r.Status) && len(r.Tags) == 0 {
			untagged++
		}
		for _, t := range r.Tags {
			total[t]++
			if byKind[t] == nil {
				byKind[t] = map[string]int{}
			}
			byKind[t][r.Kind]++
		}
	}
	return total, byKind, untagged
}

func presetTagVocab(p *preset.Preset) map[string][]string {
	vocab := map[string][]string{}
	add := func(term, cat string) {
		k := strings.ToLower(term)
		if !slices.Contains(vocab[k], cat) {
			vocab[k] = append(vocab[k], cat)
		}
	}
	for _, k := range p.Kinds {
		add(k.Name, "kind")
		for _, c := range k.Classes {
			add(c, "class")
		}
	}
	for _, c := range p.Classes {
		add(c, "class")
	}
	for _, s := range p.Statuses {
		add(s.Name, "status")
	}
	for _, pr := range p.Priorities {
		add(pr, "priority")
	}
	for _, ef := range p.Efforts {
		add(ef, "effort")
	}
	for _, res := range p.Results {
		add(res, "result")
	}
	for _, cats := range vocab {
		slices.Sort(cats)
	}
	return vocab
}

func buildTagEntries(total map[string]int, byKind map[string]map[string]int, vocab map[string][]string) []TagEntry {
	entries := make([]TagEntry, 0, len(total))
	for t, n := range total {
		entries = append(entries, TagEntry{
			Tag:     t,
			Total:   n,
			ByKind:  byKind[t],
			Overlap: slices.Clone(vocab[strings.ToLower(t)]),
		})
	}
	slices.SortFunc(entries, func(a, b TagEntry) int {
		return cmp.Or(cmp.Compare(b.Total, a.Total), strings.Compare(a.Tag, b.Tag))
	})
	return entries
}

func markNearTags(entries []TagEntry) int {
	pairs := 0
	for i := range entries {
		for j := i + 1; j < len(entries); j++ {
			if index.IsCloseTag(entries[i].Tag, entries[j].Tag) {
				pairs++
				entries[i].Near = append(entries[i].Near, entries[j].Tag)
				entries[j].Near = append(entries[j].Near, entries[i].Tag)
			}
		}
		slices.Sort(entries[i].Near)
	}
	return pairs
}

func buildTagAudit(entries []TagEntry, nearPairs, untagged int) TagAudit {
	a := TagAudit{
		Distinct:     len(entries),
		NearPairs:    nearPairs,
		UntaggedOpen: untagged,
	}
	for _, e := range entries {
		if e.Total == 1 {
			a.SingleUse++
		}
		if len(e.Overlap) > 0 {
			a.OverlapCount++
		}
	}
	return a
}

func filterAuditEntries(entries []TagEntry) []TagEntry {
	out := make([]TagEntry, 0, len(entries))
	for _, e := range entries {
		if len(e.Overlap) > 0 || len(e.Near) > 0 || e.Total == 1 {
			out = append(out, e)
		}
	}
	return out
}

// Text formats the tag inventory and audit summary in plain aligned text. It shows no reference to an item.
func (inv *TagInventory) Text() string {
	if len(inv.Tags) == 0 {
		return inv.emptyText()
	}
	tagW, countW := 0, 0
	for _, e := range inv.Tags {
		tagW = max(tagW, len(e.Tag))
		countW = max(countW, len(strconv.Itoa(e.Total)))
	}
	var out strings.Builder
	for _, e := range inv.Tags {
		writeTagLine(&out, e, tagW, countW)
	}
	writeTagFooter(&out, inv.Audit)
	return out.String()
}

func (inv *TagInventory) emptyText() string {
	label := "no tags"
	if inv.AuditOnly {
		label = "no tag issues found"
	}
	if inv.Audit.UntaggedOpen > 0 {
		return fmt.Sprintf("%s; %s\n", label, untaggedPhrase(inv.Audit.UntaggedOpen))
	}
	return label + "\n"
}

func writeTagLine(out *strings.Builder, e TagEntry, tagW, countW int) {
	num := strconv.Itoa(e.Total)
	fmt.Fprintf(out, "%s%s  %s%s  (%s)",
		e.Tag, strings.Repeat(" ", tagW-len(e.Tag)),
		strings.Repeat(" ", countW-len(num)), num,
		formatKindCounts(e.ByKind),
	)
	if len(e.Overlap) > 0 {
		fmt.Fprintf(out, "  [matches %s]", strings.Join(e.Overlap, "/"))
	}
	if len(e.Near) > 0 {
		fmt.Fprintf(out, "  [near: %s]", strings.Join(e.Near, ", "))
	}
	out.WriteByte('\n')
}

func formatKindCounts(byKind map[string]int) string {
	kinds := slices.Collect(maps.Keys(byKind))
	slices.SortFunc(kinds, func(a, b string) int {
		return cmp.Or(cmp.Compare(byKind[b], byKind[a]), strings.Compare(a, b))
	})
	parts := make([]string, len(kinds))
	for i, k := range kinds {
		parts[i] = fmt.Sprintf("%s:%d", k, byKind[k])
	}
	return strings.Join(parts, ", ")
}

func writeTagFooter(out *strings.Builder, a TagAudit) {
	fmt.Fprintf(out, "%d %s (%d single-use, %d %s, %d %s); %s\n",
		a.Distinct, pluralWord(a.Distinct, "tag", "tags"),
		a.SingleUse,
		a.NearPairs, pluralWord(a.NearPairs, "near pair", "near pairs"),
		a.OverlapCount, pluralWord(a.OverlapCount, "built-in overlap", "built-in overlaps"),
		untaggedPhrase(a.UntaggedOpen),
	)
}

func untaggedPhrase(n int) string {
	return fmt.Sprintf("%d open work %s untagged", n, pluralWord(n, "item", "items"))
}

func pluralWord(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
