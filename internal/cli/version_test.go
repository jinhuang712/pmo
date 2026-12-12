package cli

import (
	"runtime/debug"
	"testing"
)

// A build that is not a release names its commit, and says when its files were changed after it; a go install of a
// tag says the tag.
func TestVersionOfABuildBetweenReleases(t *testing.T) {
	t.Parallel()
	rev := debug.BuildSetting{Key: "vcs.revision", Value: "d0b2a4d1e2f3a4b5c6d7"}
	dirty := debug.BuildSetting{Key: "vcs.modified", Value: "true"}
	clean := debug.BuildSetting{Key: "vcs.modified", Value: "false"}
	for _, tc := range []struct {
		name string
		info debug.BuildInfo
		want string
	}{
		{"clean checkout", debug.BuildInfo{Main: debug.Module{Version: "(devel)"}, Settings: []debug.BuildSetting{rev, clean}}, "0.1.5+d0b2a4d1e2f3"},
		{"changed files", debug.BuildInfo{Main: debug.Module{Version: "(devel)"}, Settings: []debug.BuildSetting{rev, dirty}}, "0.1.5+d0b2a4d1e2f3.modified"},
		{"no git", debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, "0.1.5+dev"},
		{"go install of a tag", debug.BuildInfo{Main: debug.Module{Version: "v0.1.6"}}, "0.1.6"},
		{"checkout at a tag", debug.BuildInfo{Main: debug.Module{Version: "v0.1.5"}, Settings: []debug.BuildSetting{rev, clean}}, "0.1.5+d0b2a4d1e2f3"},
		{"changed checkout at a tag", debug.BuildInfo{Main: debug.Module{Version: "v0.1.5+dirty"}, Settings: []debug.BuildSetting{rev, dirty}}, "0.1.5+d0b2a4d1e2f3.modified"},
		{"go install of a commit", debug.BuildInfo{Main: debug.Module{Version: "v0.1.6-0.20261212093000-d0b2a4d1e2f3"}}, "0.1.5+d0b2a4d1e2f3"},
	} {
		if got := versionOf("0.1.5", &tc.info); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}
