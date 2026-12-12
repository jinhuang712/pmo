package cli

import "testing"

// The note names the one older version that wrote the docs, or the newest and those before it.
func TestOlderWritersNamesTheVersions(t *testing.T) {
	for want, by := range map[string][]string{
		"pmo 0.1.11":            {"0.1.11", "0.1.11"},
		"pmo 0.1.11 and before": {"0.1.9", "0.1.11", "0.1.9"},
		"pmo 0.1.12 and before": {"0.1.12", "0.1.11"},
	} {
		if got := olderWriters(by); got != want {
			t.Errorf("%v: %q; want %q", by, got, want)
		}
	}
}
