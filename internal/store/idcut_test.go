package store

import "testing"

// TestCutEndsOnMeaning holds the IDs that the 40-character cut once broke off mid-phrase, in a project that uses pmo and in pmo itself.
func TestCutEndsOnMeaning(t *testing.T) {
	cases := []struct{ title, want string }{
		{"A backup's failed Upload keeps only its name", "a-backup-s-failed-upload-keeps"},
		{"A saved draft rises and falls back as the first sync shows", "a-saved-draft-rises-and-falls-back"},
		{"Jump to newest shows while the whole calendar is in view", "jump-to-newest-shows"},
		{"The dashboard dates a moved item from the day of the move", "the-dashboard-dates-a-moved-item"},
		{"Mailbox's servers refused every attachment", "mailbox-s-servers-refused"},
		{"The inbox and the summary of a large project are too long to read", "the-inbox-and-the-summary"},
		{"A sync request past about 1 MiB may be refused", "a-sync-request-past-about-1-mib"},
		{"Backups live in three places, and here is how", "backups-live-in-three-places-and-here"},
		{"An ID is cut in the middle of a phrase", "an-id-is-cut-in-the-middle-of-a-phrase"},
		{"A of the in on at to for from with by and or but nor so yet", "a-of-the-in-on-at-to-for-from-with-by"},
	}
	for _, c := range cases {
		if got, _ := Slug(c.title); got != c.want {
			t.Errorf("Slug(%q) = %q; want %q", c.title, got, c.want)
		}
	}
	if got := CutAtWord("editor-changelog-releases-and-the-backups", MaxIDLen); got != "editor-changelog-releases" {
		t.Errorf("a section ID = %q; want editor-changelog-releases", got)
	}
}
