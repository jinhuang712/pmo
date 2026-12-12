package store

import "testing"

// TestCutEndsOnMeaning holds the IDs that the 40-character cut once broke off mid-phrase, in gotato and in pmo.
func TestCutEndsOnMeaning(t *testing.T) {
	cases := []struct{ title, want string }{
		{"A closing's failed Recap keeps only its code", "a-closing-s-failed-recap-keeps"},
		{"A sent message rises and falls back as the first tool call shows", "a-sent-message-rises-and-falls-back"},
		{"Jump to latest shows while the whole conversation is in view", "jump-to-latest-shows"},
		{"The dashboard dates a moved item from the day of the move", "the-dashboard-dates-a-moved-item"},
		{"OpenCode's providers refused every request", "opencode-s-providers-refused"},
		{"The inbox and the summary of a large project are too long to read", "the-inbox-and-the-summary"},
		{"A plan request past about 1 MiB may be refused", "a-plan-request-past-about-1-mib"},
		{"Retries live in three places, and here is how", "retries-live-in-three-places-and-here"},
		{"An ID is cut in the middle of a phrase", "an-id-is-cut-in-the-middle-of-a-phrase"},
		{"A of the in on at to for from with by and or but nor so yet", "a-of-the-in-on-at-to-for-from-with-by"},
	}
	for _, c := range cases {
		if got, _ := Slug(c.title); got != c.want {
			t.Errorf("Slug(%q) = %q; want %q", c.title, got, c.want)
		}
	}
	if got := CutAtWord("harness-changelog-sessions-and-the-daemon", MaxIDLen); got != "harness-changelog-sessions" {
		t.Errorf("a section ID = %q; want harness-changelog-sessions", got)
	}
}
