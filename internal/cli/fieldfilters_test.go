package cli

import (
	"fmt"
	"strings"
	"testing"
)

// fieldsProject has items that differ by result, note, proof, value and tags.
func fieldsProject(t *testing.T) *queryProject {
	t.Helper()
	return newQueryProject(t, `
add objective "Quality" --id obj
add eval "Latency" --id fast --in obj
add eval "Size" --id small --in obj
add feature "Noted" --id noted --tag ui
add feature "Plain" --id plain
set fast target="10 ms" value="9 ms" result=met proof="run 3"
set small result=missed
set noted note="ask about the scope"
`)
}

// A field with no flag of its own keeps items by its words, or by whether it has a value: --result by the results of
// the preset, --note, --proof and --value by :none and :any alone, since a search of text is find's, and --tag also
// by :none and :any. Each says in JSON what it says in text, and a value a field cannot take is a usage error.
func TestTheFiltersOfFieldsKeepByAWordOrByHavingAValue(t *testing.T) {
	t.Parallel()
	p := fieldsProject(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--result", "met"}, "fast  Latency\n"},
		{[]string{"--result", "missed,met"}, "fast  Latency\nsmall  Size\n"},
		{[]string{"--kind", "feature", "--result", "met"}, ""},
		{[]string{"--note", ":any"}, "noted  Noted\n"},
		{[]string{"--kind", "feature", "--note", ":none"}, "plain  Plain\n"},
		{[]string{"--proof", ":any"}, "fast  Latency\n"},
		{[]string{"--kind", "eval", "--proof", ":none"}, "small  Size\n"},
		{[]string{"--value", ":any"}, "fast  Latency\n"},
		{[]string{"--kind", "eval", "--value", ":none"}, "small  Size\n"},
		{[]string{"--kind", "feature", "--tag", ":any"}, "noted  Noted\n"},
		{[]string{"--kind", "feature", "--tag", ":none"}, "plain  Plain\n"},
		{[]string{"--kind", "feature", "--tag", "ui,:none"}, "noted  Noted\nplain  Plain\n"},
		{[]string{"--kind", "feature", "--tag", "web"}, ""},
	} {
		if got := p.pmoOK(append([]string{"list", "--titles"}, c.args...)...); got != c.want {
			t.Errorf("%v:\n%s\nwant:\n%s", c.args, got, c.want)
		}
		ids := strings.Fields(strings.NewReplacer("Latency", "", "Size", "", "Noted", "", "Plain", "").Replace(c.want))
		want := "["
		for i, id := range ids {
			want += map[bool]string{true: ",", false: ""}[i > 0] + fmt.Sprintf(`{"id":%q}`, id)
		}
		if got := p.pmoOK(append([]string{"list", "--json", "--select", "id"}, c.args...)...); got != want+"]\n" {
			t.Errorf("%v in JSON: %s", c.args, got)
		}
	}
	if got := p.pmoOK("tree", "feature", "--tag", ":none", "--titles"); !strings.Contains(got, "Plain") || strings.Contains(got, "Noted") {
		t.Errorf("tree --tag :none:\n%s", got)
	}
	for _, args := range [][]string{{"--note", "scope"}, {"--proof", "run"}, {"--value", "9"}, {"--result", ":none"}, {"--result", "good"}} {
		if r := p.invoke("", append([]string{"list"}, args...)...); r.code != 2 || !strings.Contains(r.err, args[0]+" takes") {
			t.Errorf("%v is not refused: %+v", args, r)
		}
	}
}

// A status list that names open beside another status is refused and says to give --open on its own, where it once
// kept nothing; open alone still keeps the open items.
func TestOpenBesideAnotherStatusIsAUsageError(t *testing.T) {
	t.Parallel()
	p := fieldsProject(t)
	p.pmoOK("set", "plain", "status=verified", "proof=a run")
	r := p.invoke("", "list", "--status", "open,verified")
	if r.code != 2 || !strings.Contains(r.err, "give --open on its own") {
		t.Errorf("open beside verified: %+v", r)
	}
	if got := p.pmoOK("list", "--kind", "feature", "--status", "open", "--titles"); got != "noted  Noted\n" {
		t.Errorf("open alone:\n%s", got)
	}
	if got := p.pmoOK("list", "--kind", "feature", "--open", "--status", "idea", "--titles"); got != "noted  Noted\n" {
		t.Errorf("--open beside --status:\n%s", got)
	}
}
