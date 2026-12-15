package views

import (
	"testing"
	"time"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// A duration of a filter of a time is positive: a number of days, or a duration as Go writes it.
func TestAnAgeIsAPositiveDuration(t *testing.T) {
	for raw, want := range map[string]time.Duration{"7d": 7 * 24 * time.Hour, "48h": 48 * time.Hour, "90m": 90 * time.Minute} {
		if got, err := ParseAge(raw); err != nil || got != want {
			t.Errorf("%s: %v %v", raw, got, err)
		}
	}
	for _, raw := range []string{"0d", "-1d", "d", "-2h", "0s", "week", ""} {
		if _, err := ParseAge(raw); err == nil {
			t.Errorf("%q is taken", raw)
		}
	}
}

// What a filter takes follows the type of its key: an enum its words alone, a text :none and :any alone.
func TestAFilterTakesWhatItsKeyCanHave(t *testing.T) {
	p := preset.V1
	for _, c := range []struct {
		key, w string
		want   bool
	}{
		{"result", "met", true}, {"result", ":none", false}, {"note", ":any", true}, {"note", "scope", false},
		{"value", "9", false}, {"tags", "ui", true}, {"tags", ":none", true}, {"changed", "7d", true},
		{"changed", "7", false}, {"open_blockers", "0", true}, {"schedulable", ":any", false}, {"evidence", "proof", true},
	} {
		k, _ := RowKeyOf(c.key)
		if got := k.Fits(p, c.w); got != c.want {
			t.Errorf("%s %q: %v, want %v", c.key, c.w, got, c.want)
		}
	}
}

// :none of evidence keeps only the items that evidence applies to, where :none of owner also keeps those it does not.
func TestNoneOfEvidenceKeepsOnlyWhereItApplies(t *testing.T) {
	none := []string{}
	now := time.Now()
	applies := index.Row{Facts: &index.Facts{Evidence: &none, Owner: &none}}
	away := index.Row{Facts: &index.Facts{}}
	if !(KeyFilter{Name: "evidence", Want: []string{FactNone}}).Keeps(applies, now) || (KeyFilter{Name: "evidence", Want: []string{FactNone}}).Keeps(away, now) {
		t.Errorf("evidence :none")
	}
	if !(KeyFilter{Name: "owner", Want: []string{FactNone}}).Keeps(away, now) {
		t.Errorf("owner :none leaves out an item it does not apply to")
	}
}
