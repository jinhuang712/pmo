package preset

import "testing"

func TestUIUXLinks(t *testing.T) {
	for _, c := range []struct {
		name, inverse, from, to string
	}{
		{"covers", "covered-by", "story", "feature"},
		{"covers", "covered-by", "story", "screen"},
		{"covers", "covered-by", "story", "objective"},
		{"leads-to", "reached-from", "screen", "screen"},
		{"used-in", "uses", "screen", "screen"},
		{"draws", "drawn-by", "screen", "story"},
		{"must-pass", "must-pass-for", "story", "taskset"},
		{"watches", "watched-by", "story", "eval"},
	} {
		if rule := V1.CheckLink(c.name, c.from, c.to); rule != "" {
			t.Errorf("%s %s -> %s: %s", c.name, c.from, c.to, rule)
		}
		if l, ok := V1.LinkType(c.name); !ok || l.Inverse != c.inverse {
			t.Errorf("%s: inverse = %q, want %q", c.name, l.Inverse, c.inverse)
		}
	}
	if rule := V1.CheckLink("covers", "story", "bug"); rule == "" {
		t.Error("covers accepted a bug")
	}
}
