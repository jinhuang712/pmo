package cli

import (
	"strings"
	"testing"
)

func TestUnknownFlagAdvice(t *testing.T) {
	t.Parallel()
	p := newQueryProject(t, `add feature "Alpha" --id alpha`)
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"add", "task", "X", "--parent", "alpha"}, "add: unknown flag --parent; use --in"},
		{[]string{"add", "task", "X", "--tags", "cli"}, "add: unknown flag --tags; use --tag"},
		{[]string{"add", "task", "X", "--scopes", "internal/cli"}, "add: unknown flag --scopes; use --scope"},
		{[]string{"show", "alpha", "--full"}, "show: unknown flag --full; use --whole"},
		{[]string{"show", "alpha", "--skeleton"}, "show: unknown flag --skeleton; use --bone"},
		{[]string{"list", "--title", "Alpha"}, "list: unknown flag --title; use --titles to print titles only, or pmo find <text> to search by title"},
		{[]string{"list", "--tags", "cli"}, "list: unknown flag --tags; use --tag"},
		{[]string{"list", "--all"}, "list: unknown flag --all; use --whole"},
		{[]string{"plan", "alpha", "--checkpoint", "c1"}, "plan: unknown flag --checkpoint; use --in"},
		{[]string{"set", "alpha", "--body-append", "more"}, "set: unknown flag --body-append; use --append"},
		{[]string{"tree", "--summary"}, "tree: unknown flag --summary; tree prints summaries by default"},
		{[]string{"add", "task", "X", "--priorty", "P1"}, "add: unknown flag --priorty; did you mean --priority?"},
		{[]string{"set", "alpha", "--prioirty=P1"}, "set: unknown flag --prioirty=P1; did you mean --priority?"},
		{[]string{"add", "decision", "X", "--checkpoint", "c1"}, "add: unknown flag --checkpoint\n"},
		{[]string{"check", "--no-id"}, "check: unknown flag --no-id\n"},
		{[]string{"add", "task", "X", "--no-id"}, "add: unknown flag --no-id\n"},
		{[]string{"batch", "--fields", "id"}, "batch: unknown flag --fields\n"},
		{[]string{"summary", "--checkpoint", "c1"}, "summary: unknown flag --checkpoint\n"},
		{[]string{"plan", "alpha", "--module", "app"}, "plan: unknown flag --module\n"},
		{[]string{"summary", "--module", "app"}, "summary: unknown flag --module; use --in"},
		{[]string{"show", "alpha", "--nosuchflag"}, "show: unknown flag --nosuchflag\n"},
	}
	for _, tc := range cases {
		r := p.invoke("", tc.args...)
		if r.code != 2 || !strings.Contains(r.err, tc.want) {
			t.Errorf("%v: exit %d, stderr %q, want %q", tc.args, r.code, r.err, tc.want)
		}
	}
}
