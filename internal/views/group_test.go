package views

import (
	"slices"
	"strconv"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// A list key puts a row under each of its values, the groups come in the order of their values with the missing
// one last, and a second key splits each group.
func TestGroupsFollowTheOrderOfTheirValues(t *testing.T) {
	rows := []index.Row{
		{ID: "a", Priority: "P2", Tags: []string{"ui", "cli"}},
		{ID: "b", Tags: []string{"cli"}},
		{ID: "c", Priority: "P0"},
	}
	keys, err := ParseBy([]string{"tags", "priority"})
	if err != nil {
		t.Fatal(err)
	}
	gs := GroupRows(preset.V1, keys, rows)
	var got []string
	for _, g := range gs {
		got = append(got, g.Value)
	}
	if !slices.Equal(got, []string{"cli", "ui", GroupNone}) || !slices.Equal(gs[0].Rows, []int{0, 1}) {
		t.Errorf("groups: %v %+v", got, gs)
	}
	if in := gs[0].Groups; len(in) != 2 || in[0].Value != "P2" || in[1].Value != GroupNone {
		t.Errorf("the groups of cli: %+v", in)
	}
	grid := GroupGrid(preset.V1, keys[1], gs, func(at []int) []string { return []string{strconv.Itoa(len(at))} })
	if !slices.Equal(grid.Cols, []string{"P0", "P2", GroupNone}) || grid.Cells[2][0][0] != "1" || grid.Cells[0][0][0] != "0" {
		t.Errorf("grid: %+v", grid)
	}
	if _, err := ParseBy([]string{"kind", "status", "priority"}); err == nil {
		t.Errorf("three keys grouped")
	}
}
