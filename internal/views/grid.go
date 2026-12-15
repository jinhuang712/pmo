package views

import (
	"strings"
	"unicode/utf8"
)

// cellWidth is the widest a cell is written before its words go on to the next line.
const cellWidth = 32

// emptyCell stands in a cell that holds nothing.
const emptyCell = "·"

// Grid is a table of two keys: a row for each value of the first, a column for each value of the second, and in each
// cell its words, such as the IDs of the items there or their count. The matrix and a list grouped by two keys
// write it the same way.
type Grid struct {
	Rows, Cols []string
	// Cells holds the words of each cell, by row and then by column.
	Cells [][][]string
}

// gridLayout is the grid laid out: the lines of each cell, and the width of each column.
type gridLayout struct {
	cells      [][][]string // for each row and column, the lines of the cell
	widths     []int
	labelWidth int
}

func (g Grid) layout() gridLayout {
	l := gridLayout{cells: make([][][]string, len(g.Rows)), widths: make([]int, len(g.Cols))}
	for j, h := range g.Cols {
		l.widths[j] = utf8.RuneCountInString(h)
	}
	for i, r := range g.Rows {
		l.labelWidth = max(l.labelWidth, utf8.RuneCountInString(r))
		l.cells[i] = make([][]string, len(g.Cols))
		for j := range g.Cols {
			l.cells[i][j] = wrapCell(g.Cells[i][j])
			l.widths[j] = max(l.widths[j], widest(l.cells[i][j]))
		}
	}
	return l
}

// line writes a label and the parts of a row, with no space left at its end.
func (l gridLayout) line(label string, parts []string) string {
	return strings.TrimRight(pad(label, l.labelWidth)+"  "+strings.Join(parts, "  "), " ") + "\n"
}

// rowLines writes the lines of one row of the grid: as many as its tallest cell.
func (l gridLayout) rowLines(label string, cells [][]string) string {
	var out strings.Builder
	for n := range rowHeight(cells) {
		parts := make([]string, len(l.widths))
		for j := range l.widths {
			text := ""
			if n < len(cells[j]) {
				text = cells[j][n]
			}
			parts[j] = pad(text, l.widths[j])
		}
		if n > 0 {
			label = ""
		}
		out.WriteString(l.line(label, parts))
	}
	return out.String()
}

// Text writes the grid as plain text: a head of the columns, a rule under it, and the rows, lined up.
func (g Grid) Text() string {
	l := g.layout()
	head := make([]string, len(g.Cols))
	rule := make([]string, len(g.Cols))
	for j, h := range g.Cols {
		head[j] = pad(h, l.widths[j])
		rule[j] = strings.Repeat("-", l.widths[j])
	}
	var out strings.Builder
	out.WriteString(l.line("", head) + l.line(strings.Repeat("-", l.labelWidth), rule))
	for i, r := range g.Rows {
		out.WriteString(l.rowLines(r, l.cells[i]))
	}
	return out.String()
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

// wrapCell writes the words of a cell, comma-separated, on lines that are not wider than cellWidth, unless one word is.
func wrapCell(words []string) []string {
	if len(words) == 0 {
		return []string{emptyCell}
	}
	var lines []string
	cur := ""
	for i, w := range words {
		piece := w
		if i < len(words)-1 {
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
