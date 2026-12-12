package views

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// The one road: the waits across modules set the steps, each module's own road keeps its order within them, a cycle
// comes after every step, and the closed come last. Now is building or claimed, and next is the first open one in the
// order that is not now and not standing still.
func TestTheOneRoadFollowsTheWaitsAndEachModulesRoad(t *testing.T) {
	p := preset.V1
	cp := func(id, module, status string) index.Row {
		return index.Row{ID: id, Kind: "checkpoint", Module: module, Status: status, Title: id}
	}
	rows := []index.Row{
		cp("m1", "models", "verified"), cp("m2", "models", "building"), cp("m3", "models", "agreed"),
		cp("r1", "runtime", "claimed"), cp("r2", "runtime", "agreed"), cp("r3", "runtime", "archived"),
		cp("d1", "desktop", "on-hold"), cp("d2", "desktop", "agreed"),
		cp("c1", "eval", "agreed"), cp("c2", "eval", "agreed"),
		{ID: "gate", Kind: "milestone", Module: "runtime", Status: "agreed"},
	}
	links := []index.LinkRow{
		{Src: "d1", Type: "waits-for", Dst: "gate"},
		{Src: "gate", Type: "waits-for", Dst: "r2"},
		{Src: "r2", Type: "waits-for", Dst: "m1"},
		{Src: "r2", Type: "waits-for", Dst: "r3"},
		{Src: "c1", Type: "waits-for", Dst: "c2"},
		{Src: "c2", Type: "waits-for", Dst: "c1"},
	}
	var got []string
	for _, s := range newRoad(p, rows, links).sequence(rows) {
		got = append(got, fmt.Sprintf("%s:%d:%s", s.ID, s.Step, s.Place))
	}
	want := "m2:1:now r1:1:now m3:2:next r2:2:later d1:3:later d2:4:later c1:0:later c2:0:later m1:0:done"
	if strings.Join(got, " ") != want {
		t.Errorf("got  %s\nwant %s", strings.Join(got, " "), want)
	}
}
