package cli

import (
	"slices"
	"testing"
)

// set takes field=value, --field value, --field=value and a field followed by its value, and leaves the ID and
// the flags that are no field as they are.
func TestSetArgsTakeTheFormsAgentsReachFor(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ in, want []string }{
		{[]string{"a", "--status", "verified", "--proof", "TestA"}, []string{"a", "status=verified", "proof=TestA"}},
		{[]string{"a", "title", "A title=with sign"}, []string{"a", "title=A title=with sign"}},
		{[]string{"-q", "status", "--status=agreed", "--body", "-"}, []string{"-q", "status", "status=agreed", "--body", "-"}},
		{[]string{"a", "--body", "status", "priority=P1"}, []string{"a", "--body", "status", "priority=P1"}},
		{[]string{"a", "--append", "note", "--", "title=@lit"}, []string{"a", "--append", "note", "--", "title=@lit"}},
		{[]string{"a", "note=", "--json"}, []string{"a", "note=", "--json"}},
	} {
		if got := setArgs(tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("%q: %q, want %q", tc.in, got, tc.want)
		}
	}
}
