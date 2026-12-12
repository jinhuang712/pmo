package cli

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

// A line of the one road is grouped by its step, a cycle or done, and only now and next carry a label.
func TestTheOneRoadGroupsAndLabels(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		stop        engine.Stop
		head, label string
	}{
		{engine.Stop{Step: 2, Place: "next"}, "step 2", "next"},
		{engine.Stop{Step: 1, Place: "now"}, "step 1", "now"},
		{engine.Stop{Place: "later"}, "waits in a cycle", ""},
		{engine.Stop{Place: "done"}, "done", ""},
	} {
		if head, label := sequenceHead(tt.stop), sequencePlace(tt.stop.Place); head != tt.head || label != tt.label {
			t.Errorf("%+v: %q %q, want %q %q", tt.stop, head, label, tt.head, tt.label)
		}
	}
}
