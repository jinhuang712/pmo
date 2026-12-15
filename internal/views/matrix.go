package views

import (
	"cmp"
	"fmt"
	"slices"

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

// grid lays the matrix out as a Grid: classes down, efforts across, and the IDs in each cell.
func (m *Matrix) grid() Grid {
	g := Grid{Cells: make([][][]string, len(m.Classes))}
	for _, e := range m.Efforts {
		g.Cols = append(g.Cols, labelOr(e))
	}
	for i, c := range m.Classes {
		g.Rows = append(g.Rows, labelOr(c))
		g.Cells[i] = make([][]string, len(m.Efforts))
		for j, e := range m.Efforts {
			g.Cells[i][j] = m.Cells[c][e]
		}
	}
	return g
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
	return m.grid().Text() + fmt.Sprintf("%d open features, %d with an effort\n", m.Open, m.Rated)
}

func labelOr(v string) string {
	if v == "" {
		return none
	}
	return v
}
