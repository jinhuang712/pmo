package cli

import (
	"encoding/json"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

func TestWithBrokenAddsTheLinksAfterTheKeysOfTheResult(t *testing.T) {
	broken := []engine.BrokenLink{{ID: "a", Link: "x.png"}}
	cases := []struct {
		v    any
		want string
	}{
		{map[string]string{"id": "a"}, `{"id":"a","broken_links":[{"id":"a","link":"x.png"}]}`},
		{struct{}{}, `{"broken_links":[{"id":"a","link":"x.png"}]}`},
		{[]string{"a", "b"}, `{"broken_links":[{"id":"a","link":"x.png"}],"result":["a","b"]}`},
	}
	for _, tc := range cases {
		v, err := withBroken(tc.v, broken)
		if err != nil {
			t.Fatal(err)
		}
		got, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != tc.want {
			t.Errorf("withBroken(%v) = %s, want %s", tc.v, got, tc.want)
		}
	}
	if v, err := withBroken([]int{1}, nil); err != nil {
		t.Fatal(err)
	} else if ints, ok := v.([]int); !ok || len(ints) != 1 {
		t.Errorf("no break leaves the value as it is: %v %v", v, err)
	}
	if lines := brokenLines(broken); len(lines) != 1 || lines[0] != "broken link in a: x.png is not found" {
		t.Errorf("brokenLines = %q", lines)
	}
}
