package cli

import (
	"runtime/debug"
	"strings"
)

// build is "release" in a program that scripts/build-release.sh built for a tag, which sets it with -X.
var build = ""

// revisionLength is how much of the commit a build that is not a release shows: as much as git needs to find it
// in a repository of many thousand commits.
const revisionLength = 12

// shownVersion is the version that `pmo version` prints. A release says its version alone. Any other build says the
// commit it was built from after a plus, and that its files were changed after that commit, since between two
// releases Version still names the last one, and two builds of one version can then do different things.
func shownVersion() string {
	info, ok := debug.ReadBuildInfo()
	if build == "release" || !ok {
		return Version
	}
	return versionOf(Version, info)
}

// versionOf is the version of a build that the release script did not make, from what Go recorded in it.
func versionOf(version string, info *debug.BuildInfo) string {
	var revision, modified string
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.modified":
			modified = s.Value
		}
	}
	// A go install of a tag records the tag and no commit. A build in a checkout records a commit, and the tag too
	// when the checkout stands on one, and it names its commit like any other build from a checkout.
	if tag := info.Main.Version; revision == "" && isReleaseTag(tag) {
		return strings.TrimPrefix(tag, "v")
	}
	if revision == "" {
		revision = pseudoRevision(info.Main.Version)
	}
	if revision == "" {
		return version + "+dev"
	}
	revision = revision[:min(len(revision), revisionLength)]
	if modified == "true" {
		return version + "+" + revision + ".modified"
	}
	return version + "+" + revision
}

// isReleaseTag reports whether the module version Go recorded is a tag, such as v0.1.10, and not "(devel)" or a
// pseudo-version that names a commit, such as v0.1.11-0.20261212093000-d0b2a4d1e2f3.
func isReleaseTag(v string) bool {
	if !strings.HasPrefix(v, "v") || strings.ContainsAny(v, "-+") {
		return false
	}
	return strings.Count(v, ".") == 2
}

// pseudoRevision is the commit that a pseudo-version names, the part after its last hyphen, or "" for none. A go
// install of a commit records one in place of the settings of git.
func pseudoRevision(v string) string {
	if strings.Count(v, "-") < 2 {
		return ""
	}
	return v[strings.LastIndex(v, "-")+1:]
}
