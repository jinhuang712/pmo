package cli

import "github.com/jinhuang712/pmo/internal/engine"

// listNames works on the rows left after filtering and limiting. Keep the
// original titles intact for --select, sorting, grouping and JSON.
func (c *call) listNames(rows []engine.Row, mode granularity) func(int) string {
	if !c.refs.Hides() {
		return func(i int) string { return rows[i].Title }
	}
	names := make([]string, len(rows))
	byTitle := make(map[string][]int)
	for i, row := range rows {
		names[i] = row.Title
		byTitle[row.Title] = append(byTitle[row.Title], i)
	}
	ties := repeatedNames(byTitle)
	kinds := make([]string, len(rows))
	ties = splitNames(ties, func(i int) string { return rows[i].Kind }, func(i int, kind string) {
		if mode == granTitles {
			kinds[i] = kind
		}
	})
	prefix := func(i int, context string) {
		if context != "" {
			names[i] = context + " › " + names[i]
		}
	}
	ties = splitNames(ties, func(i int) string { return c.listContext(rows[i].EParent) }, prefix)
	ties = splitNames(ties, func(i int) string { return c.listContext(rows[i].Module) }, prefix)
	for _, group := range ties {
		for _, i := range group {
			names[i] += " (ambiguous)"
		}
	}
	return func(i int) string { return engine.Cols(kinds[i], names[i]) }
}

// A parent that is missing or has no name cannot safely stand in for its ID.
func (c *call) listContext(id string) string {
	if id == "" {
		return ""
	}
	name, _ := c.itemTitle(id)
	return name
}

func repeatedNames(groups map[string][]int) [][]int {
	var ties [][]int
	for _, group := range groups {
		if len(group) > 1 {
			ties = append(ties, group)
		}
	}
	return ties
}

// Compare displayed titles, never the underlying IDs. Add a qualifier
// only where it distinguishes members of a group still tied.
func splitNames(groups [][]int, value func(int) string, distinguish func(int, string)) [][]int {
	var ties [][]int
	for _, group := range groups {
		parts := make(map[string][]int)
		for _, i := range group {
			key := value(i)
			parts[key] = append(parts[key], i)
		}
		if len(parts) > 1 {
			for _, i := range group {
				distinguish(i, value(i))
			}
		}
		ties = append(ties, repeatedNames(parts)...)
	}
	return ties
}
