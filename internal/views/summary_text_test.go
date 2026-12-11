package views

import (
	"testing"
	"time"

	"github.com/jinhuang712/pmo/internal/preset"
)

func TestSummaryTextStoreLag(t *testing.T) {
	t.Parallel()
	atStore := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC).Unix()
	atWork := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC).Unix()

	cases := []struct {
		name  string
		store *StoreState
		want  string
	}{
		{
			name:  "only store behind",
			store: &StoreState{CommitsBehind: 1, LastUpdatedAt: atStore, WorkCommitsBehind: 1, WorkUpdatedAt: atStore},
			want:  "store: 1 commit behind HEAD (last updated 2026-12-10)\n",
		},
		{
			name:  "shadow work with synced store",
			store: &StoreState{WorkCommitsBehind: 1, WorkUpdatedAt: atWork},
			want:  "store: 1 code commit since last work-item update (last work update 2026-12-08)\n",
		},
		{
			name:  "both raw behind and deeper work lag",
			store: &StoreState{CommitsBehind: 2, LastUpdatedAt: atStore, WorkCommitsBehind: 5, WorkUpdatedAt: atWork},
			want:  "store: 2 commits behind HEAD (last updated 2026-12-10); 5 code commits since last work-item update\n",
		},
	}
	for _, tc := range cases {
		s := &Summary{Store: tc.store}
		if got := s.Text(preset.V1); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
