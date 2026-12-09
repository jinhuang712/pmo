package synth_test

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/rank"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/synth"
)

// planned is the large store with work in its checkpoints: each delivers features, most of them at a place in its
// order, and one in ten by a former ID.
func planned(t *testing.T) *store.Model {
	t.Helper()
	m, err := store.Parse(synth.Store(synth.Large))
	if err != nil {
		t.Fatal(err)
	}
	var features, checkpoints []string
	for _, id := range m.IDs() {
		switch m.Items[id].Kind {
		case "feature":
			features = append(features, id)
		case "checkpoint":
			checkpoints = append(checkpoints, id)
		}
	}
	steps := rank.Spread(len(features))
	for i, f := range features {
		target := f
		if was := m.Items[f].Was; i%10 == 0 && len(was) > 0 {
			target = was[0]
		}
		m.Items[checkpoints[i%len(checkpoints)]].AddLink(store.Link{Type: "delivers", Target: target})
		if i%4 != 0 {
			m.Items[f].Step = steps[len(steps)-1-i]
		}
	}
	return m
}

// shape is what a reader sees of a store: every item in tree order, and the work of every checkpoint in its order.
func shape(t *testing.T, m *store.Model) string {
	t.Helper()
	x, err := index.Build(m, preset.V1)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	rows, err := x.List(index.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&b, "%s %s %s %s\n", r.Number, r.ID, r.Kind, r.Title)
		if r.Kind != "checkpoint" {
			continue
		}
		edges, err := x.LinksOut(r.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range edges {
			fmt.Fprintf(&b, "  %s %s\n", e.Type, e.OtherID)
		}
	}
	return b.String()
}

var (
	stepField = regexp.MustCompile(`\n\nstep: [0-9a-z]+`)
	stepValue = regexp.MustCompile(` step=[0-9a-z]+`)
)

func TestUpgradeKeepsEveryItemOfALargeStoreAndItsOrder(t *testing.T) {
	m := planned(t)
	before := shape(t, m)
	v1 := m.Bytes()
	up := m.Copy()
	if !up.Upgrade() {
		t.Fatal("not upgraded")
	}
	again, err := store.Parse(up.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(again.IDs(), m.IDs()) {
		t.Fatal("the items differ")
	}
	if after := shape(t, again); after != before {
		t.Fatal("the items or the work are in another order after the upgrade")
	}
	if !strings.Contains(before, "  delivers ") {
		t.Fatal("the store has no work, so the test proves nothing")
	}
	// the text form differs in the first line, the steps and nothing else
	strip := func(data []byte) string {
		text := stepField.ReplaceAllString(string(data), "")
		_, rest, _ := strings.Cut(stepValue.ReplaceAllString(text, ""), "\n")
		return rest
	}
	if strip(v1) != strip(again.Bytes()) {
		t.Fatal("the upgrade changed more than the steps")
	}
	if bytes.Contains(again.Bytes(), []byte("\nstep: ")) {
		t.Fatal("an item kept its step")
	}
}
