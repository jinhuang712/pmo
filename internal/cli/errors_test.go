package cli

import "testing"

func TestWantsJSONReadsTheRawArguments(t *testing.T) {
	for _, c := range []struct {
		args []string
		want bool
	}{
		{[]string{"show", "x", "--json"}, true},
		{[]string{"--json", "show", "x"}, true},
		{[]string{"show", "--json=true"}, true},
		{[]string{"show", "-json"}, true},
		{[]string{"show", "--json=false"}, false},
		{[]string{"show", "--", "--json"}, false},
		{[]string{"show", "--jsonl"}, false},
		{[]string{"show", "json"}, false},
		{nil, false},
	} {
		if got := wantsJSON(c.args); got != c.want {
			t.Errorf("wantsJSON(%v) = %v, want %v", c.args, got, c.want)
		}
	}
}
