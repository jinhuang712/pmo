package cli

import (
	"encoding/json"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

func TestWithLinksAddsTheLinksAfterTheKeysOfTheResult(t *testing.T) {
	broken := engine.Links{Broken: []engine.BrokenLink{{ID: "a", Link: "x.png"}}}
	both := engine.Links{Kept: []engine.KeptLink{{ID: "b", Was: "y.png", Now: "../y.png"}}, Broken: broken.Broken}
	cases := []struct {
		v     any
		links engine.Links
		want  string
	}{
		{map[string]string{"id": "a"}, broken, `{"id":"a","broken_links":[{"id":"a","link":"x.png"}]}`},
		{struct{}{}, broken, `{"broken_links":[{"id":"a","link":"x.png"}]}`},
		{[]string{"a", "b"}, broken, `{"result":["a","b"],"broken_links":[{"id":"a","link":"x.png"}]}`},
		{map[string]string{"id": "a"}, both, `{"id":"a","kept_links":[{"id":"b","was":"y.png","now":"../y.png"}],"broken_links":[{"id":"a","link":"x.png"}]}`},
	}
	for _, tc := range cases {
		v, err := withAside(tc.v, aside{links: tc.links})
		if err != nil {
			t.Fatal(err)
		}
		got, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != tc.want {
			t.Errorf("withAside(%v) = %s, want %s", tc.v, got, tc.want)
		}
	}
	if v, err := withAside([]int{1}, aside{}); err != nil {
		t.Fatal(err)
	} else if ints, ok := v.([]int); !ok || len(ints) != 1 {
		t.Errorf("no link kept or broken leaves the value as it is: %v %v", v, err)
	}
	want := []string{"kept link in b: y.png is now ../y.png", "broken link in a: x.png is not found"}
	if lines := linkLines(both); len(lines) != 2 || lines[0] != want[0] || lines[1] != want[1] {
		t.Errorf("linkLines = %q", lines)
	}
}
