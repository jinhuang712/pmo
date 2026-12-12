package cli

import (
	"slices"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

// The preset that help prints is the preset of the engine: every kind and every link type is in it, and the commands all have a tier.
func TestDescribePresetHoldsThePreset(t *testing.T) {
	p := engine.New(engine.Options{}).Preset()
	info := describePreset(p)
	var kinds, links []string
	for _, k := range info.Kinds {
		kinds = append(kinds, k.Name)
	}
	for _, l := range info.Links {
		links = append(links, l.Name)
	}
	if !slices.Equal(kinds, p.KindNames()) || !slices.Equal(links, p.LinkTypeNames()) || len(info.Statuses) != len(p.Statuses) {
		t.Errorf("kinds %v, links %v, statuses %d", kinds, links, len(info.Statuses))
	}
	for _, l := range info.Links {
		if has := len(l.Results) > 0; has != slices.Contains(l.Values, engine.ValueResult) {
			t.Errorf("link %s: values %v, results %v", l.Name, l.Values, l.Results)
		}
	}
	for _, c := range commands {
		if c.group.key == "" || c.risk == "" {
			t.Errorf("%s has no group or no risk: %+v %q", c.name, c.group, c.risk)
		}
	}
}
