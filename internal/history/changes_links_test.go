package history

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

func TestLinkResultsFollowTheCheckThroughRenames(t *testing.T) {
	const item = "pmo 2\n\n== work\nkind: task\n\n"
	a := modelOf(t, item+"link: must-pass old result=met\n\n== old\nkind: taskset\n")
	b := modelOf(t, item+"link: must-pass new result=met\n\n== new\nkind: taskset\n\nwas: old\n")
	c := modelOf(t, item+"link: must-pass new result=missed\n\n== new\nkind: taskset\n\nwas: old\n")
	d := modelOf(t, item+"== new\nkind: taskset\n\nwas: old\n")
	for _, step := range []struct {
		before, after *store.Model
		want          string
	}{
		{store.New(), a, "added; link + must-pass old; must-pass old result - → met"},
		{a, b, ""},
		{a, c, "must-pass new result met → missed"},
		{c, d, "link − must-pass new; must-pass new result missed → -"},
		{d, b, "link + must-pass new; must-pass new result - → met"},
	} {
		got := wordsOf(NewPair(step.before, step.after, "delivers").withBirth("work"))
		if got != step.want {
			t.Errorf("got %q, want %q", got, step.want)
		}
	}
}

func TestMergedCheckDoesNotReplaceTheSurvivingLinksResult(t *testing.T) {
	const work = "pmo 2\n\n== work\nkind: task\n\nlink: must-pass kept result=missed\n"
	a := modelOf(t, work+"link: must-pass old result=met\n\n== kept\nkind: taskset\n\n== old\nkind: taskset\n")
	b := modelOf(t, work+"\n== kept\nkind: taskset\n\nwas: old\n")
	if got := wordsOf(NewPair(a, b, "delivers").Item("work")); got != "" {
		t.Errorf("surviving link is still missed, got %q", got)
	}
}
