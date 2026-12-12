package views

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// Matrix is the open items of the kinds that have a class, as a grid of class against effort.
type Matrix struct {
	Classes []string `json:"classes"` // the rows
	Efforts []string `json:"efforts"` // the columns, with "" for none last
	// Cells holds the IDs for each class and effort, by class and then by effort.
	Cells map[string]map[string][]string `json:"cells"`
	Open  int                            `json:"open"`  // how many open items there are
	Rated int                            `json:"rated"` // how many of them have an effort
}

// MakeMatrix collects the open items of the kinds that have a class.
func MakeMatrix(x *index.Index, p *preset.Preset, in string) (*Matrix, error) {
	rows, err := x.List(index.Filter{Kinds: p.ClassKinds(), In: in})
	if err != nil {
		return nil, err
	}
	m := &Matrix{
		Classes: slices.Clone(p.Classes),
		Efforts: append(slices.Clone(p.Efforts), ""),
		Cells:   map[string]map[string][]string{},
	}
	groups := featureGroups(p, rows)
	for _, r := range rows {
		if p.IsClosed(r.Status) || groups[r.ID] {
			continue
		}
		m.Open++
		if r.Effort != "" {
			m.Rated++
		}
		class := cmp.Or(r.Class, p.DefaultClass)
		if m.Cells[class] == nil {
			m.Cells[class] = map[string][]string{}
		}
		m.Cells[class][r.Effort] = append(m.Cells[class][r.Effort], r.ID)
	}
	return m, nil
}

// none is the heading of the column of the items that have no effort.
const none = "(none)"

// cellWidth is the widest a cell is written before its IDs go on to the next line.
const cellWidth = 32

// emptyCell stands in a cell that holds nothing.
const emptyCell = "·"

// grid is the matrix laid out: the lines of each cell, and the width of each column.
type grid struct {
	heads      []string
	cells      [][][]string // for each row and column, the lines of the cell
	widths     []int
	labelWidth int
}

func (m *Matrix) layout() grid {
	g := grid{heads: make([]string, len(m.Efforts)), cells: make([][][]string, len(m.Classes))}
	for i, e := range m.Efforts {
		g.heads[i] = labelOr(e)
	}
	g.widths = make([]int, len(g.heads))
	for i, c := range m.Classes {
		g.labelWidth = max(g.labelWidth, utf8.RuneCountInString(labelOr(c)))
		g.cells[i] = make([][]string, len(g.heads))
		for j, e := range m.Efforts {
			g.cells[i][j] = wrapCell(m.Cells[c][e])
			g.widths[j] = max(g.widths[j], utf8.RuneCountInString(g.heads[j]), widest(g.cells[i][j]))
		}
	}
	return g
}

// line writes a label and the parts of a row, with no space left at its end.
func (g grid) line(label string, parts []string) string {
	return strings.TrimRight(pad(label, g.labelWidth)+"  "+strings.Join(parts, "  "), " ") + "\n"
}

// rowLines writes the lines of one row of the grid: as many as its tallest cell.
func (g grid) rowLines(label string, cells [][]string) string {
	var out strings.Builder
	for n := range rowHeight(cells) {
		parts := make([]string, len(g.heads))
		for j := range g.heads {
			text := ""
			if n < len(cells[j]) {
				text = cells[j][n]
			}
			parts[j] = pad(text, g.widths[j])
		}
		if n > 0 {
			label = ""
		}
		out.WriteString(g.line(label, parts))
	}
	return out.String()
}

// Text writes the grid as plain text, with its columns lined up. Its cells are IDs, which r counts.
func (m *Matrix) Text(r *Refs) string {
	for _, byEffort := range m.Cells {
		for _, ids := range byEffort {
			for _, id := range ids {
				r.ID(id)
			}
		}
	}
	g := m.layout()
	head := make([]string, len(g.heads))
	rule := make([]string, len(g.heads))
	for j, h := range g.heads {
		head[j] = pad(h, g.widths[j])
		rule[j] = strings.Repeat("-", g.widths[j])
	}
	var out strings.Builder
	out.WriteString(g.line("", head) + g.line(strings.Repeat("-", g.labelWidth), rule))
	for i, c := range m.Classes {
		out.WriteString(g.rowLines(labelOr(c), g.cells[i]))
	}
	fmt.Fprintf(&out, "%d open features, %d with an effort\n", m.Open, m.Rated)
	return out.String()
}

func labelOr(v string) string {
	if v == "" {
		return none
	}
	return v
}

func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-utf8.RuneCountInString(s)))
}

func widest(lines []string) int {
	w := 0
	for _, l := range lines {
		w = max(w, utf8.RuneCountInString(l))
	}
	return w
}

func rowHeight(row [][]string) int {
	h := 1
	for _, c := range row {
		h = max(h, len(c))
	}
	return h
}

// wrapCell writes the IDs of a cell, comma-separated, on lines that are not wider than cellWidth, unless one ID is.
func wrapCell(ids []string) []string {
	if len(ids) == 0 {
		return []string{emptyCell}
	}
	var lines []string
	cur := ""
	for i, id := range ids {
		piece := id
		if i < len(ids)-1 {
			piece += ","
		}
		switch {
		case cur == "":
			cur = piece
		case utf8.RuneCountInString(cur)+1+utf8.RuneCountInString(piece) <= cellWidth:
			cur += " " + piece
		default:
			lines = append(lines, cur)
			cur = piece
		}
	}
	return append(lines, cur)
}
