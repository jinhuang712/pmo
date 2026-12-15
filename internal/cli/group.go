package cli

import (
	"encoding/json"
	"reflect"
	"slices"
	"strconv"

	"github.com/jinhuang712/pmo/internal/engine"
)

// byUsage says what --by takes.
const byUsage = "group by one key, any field or derived fact of a row, or by two, a comma between them, into a grid; " +
	"an item with no value goes under -, and one with several, such as tags, under each"

// groupedJSON is a list grouped by its keys.
type groupedJSON struct {
	By     []string    `json:"by"`
	Groups []groupJSON `json:"groups"`
}

// groupJSON is one group: its value, how many items it holds, and its items, or the groups of the second key.
type groupJSON struct {
	Value  string            `json:"value"`
	Count  int               `json:"count"`
	Items  []json.RawMessage `json:"items,omitempty"`
	Groups []groupJSON       `json:"groups,omitempty"`
}

// writeGrouped prints rows grouped by the keys that --by names: under a heading for each value of one key, or as a
// grid of two, with the IDs or, under --count, the counts in its cells.
func (c *call) writeGrouped(rows []engine.Row, by []string, mode granularity, num func(engine.Row) string) error {
	keys, err := engine.ParseBy(by)
	if err != nil {
		return err
	}
	groups := engine.GroupRows(c.p, keys, rows)
	switch {
	case c.json:
		return c.writeGroupedJSON(rows, keys, groups, mode)
	case len(keys) == 1:
		c.writeHeadings(rows, keys[0], groups, mode, num)
		return nil
	case mode != granDefault && mode != granCount:
		return usageErr("list: --by with two keys draws a grid of IDs, and takes no --titles, --summary or --full")
	}
	c.writeGrid(rows, keys, groups, mode)
	return nil
}

// writeHeadings prints a heading `key: value (N)` for each group, and under it its rows unless only counts are asked.
func (c *call) writeHeadings(rows []engine.Row, key engine.RowKey, groups []engine.Group, mode granularity, num func(engine.Row) string) {
	titles := map[string]string{}
	for _, g := range groups {
		c.printf("%s: %s (%d)\n", key.Name, c.groupLabel(key, g.Value, titles), len(g.Rows))
		if mode == granCount {
			continue
		}
		for _, i := range g.Rows {
			c.writeListRow(rows[i], mode, num, c.subworkColumn(titles, rows[i]), "  ")
		}
	}
}

// writeGrid prints groups of two keys as a grid, as the matrix draws it.
func (c *call) writeGrid(rows []engine.Row, keys []engine.RowKey, groups []engine.Group, mode granularity) {
	titles := map[string]string{}
	cell := func(at []int) []string {
		if mode == granCount {
			return countCell(len(at))
		}
		out := make([]string, len(at))
		for j, i := range at {
			out[j] = c.nameOf(rows[i], titles)
		}
		return out
	}
	g := engine.GroupGrid(c.p, keys[1], groups, cell)
	for i, v := range g.Rows {
		g.Rows[i] = c.groupLabel(keys[0], v, titles)
	}
	for j, v := range g.Cols {
		g.Cols[j] = c.groupLabel(keys[1], v, titles)
	}
	c.printf("%s", g.Text())
}

// countCell is the cell of a count: empty for none.
func countCell(n int) []string {
	if n == 0 {
		return nil
	}
	return []string{strconv.Itoa(n)}
}

// nameOf names a row in a cell: by its ID, or by its title under --no-ids.
func (c *call) nameOf(r engine.Row, titles map[string]string) string {
	if id := c.ref(r.ID); id != "" {
		return id
	}
	titles[r.ID] = r.Title
	return r.Title
}

// groupLabel writes the value of a group: an ID by its title under --no-ids, and any other value as it is.
func (c *call) groupLabel(key engine.RowKey, v string, titles map[string]string) string {
	if !key.IDs || v == "" || v == engine.GroupNone {
		return v
	}
	if id := c.ref(v); id != "" {
		return id
	}
	return c.titleOnce(titles, v)
}

// writeGroupedJSON prints the groups as JSON, each row cut to the keys that --select names, and no rows under --count.
func (c *call) writeGroupedJSON(rows []engine.Row, keys []engine.RowKey, groups []engine.Group, mode granularity) error {
	var items []json.RawMessage
	if mode != granCount {
		var err error
		if items, err = c.selectedRows(rows); err != nil {
			return err
		}
	}
	out := groupedJSON{Groups: groupsJSON(groups, items)}
	for _, k := range keys {
		out.By = append(out.By, k.Name)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return err
	}
	return c.writeJSONBytes(raw)
}

// selectedRows writes each row as JSON, cut to the keys that --select names. The keys of the grouping itself always
// stay, and naming them leaves the rows whole.
func (c *call) selectedRows(rows []engine.Row) ([]json.RawMessage, error) {
	raw, err := json.Marshal(nonNil(rows))
	if err != nil {
		return nil, err
	}
	grouping := jsonKeys(reflect.TypeFor[groupedJSON]())
	fields := slices.DeleteFunc(slices.Clone(c.selected), func(k string) bool { return slices.Contains(grouping, k) })
	if len(fields) > 0 {
		if raw, err = selectKeys(raw, fields, jsonKeys(reflect.TypeFor[engine.Row]())); err != nil {
			return nil, err
		}
	}
	var items []json.RawMessage
	return items, json.Unmarshal(raw, &items)
}

// groupsJSON writes the groups with the items of the innermost ones, taken from items; with no items it writes the
// counts alone.
func groupsJSON(groups []engine.Group, items []json.RawMessage) []groupJSON {
	out := make([]groupJSON, len(groups))
	for i, g := range groups {
		out[i] = groupJSON{Value: g.Value, Count: len(g.Rows), Groups: groupsJSON(g.Groups, items)}
		if len(g.Groups) > 0 || items == nil {
			continue
		}
		for _, at := range g.Rows {
			out[i].Items = append(out[i].Items, items[at])
		}
	}
	return out
}
