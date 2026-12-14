package cli

import "maps"

// guides holds, by command, what its help says besides its flags. An example is a line that runs as written on a
// project once each placeholder, such as <id> or <checkpoint>, stands for an item of the right kind; the test of
// help runs every one. The git merge drivers have none, since git calls them.
var guides = joinGuides(
	changeItemGuides(), changeWhereGuides(), changeLinkGuides(), changeLabelGuides(), changeBulkGuides(),
	readShowGuides(), readChangeGuides(), readStandGuides(), readCountGuides(),
	pageGuides(), storeCheckGuides(), storeFileGuides(), storeToolGuides(),
)

// joinGuides makes one map of the guides of the groups.
func joinGuides(groups ...map[string]guide) map[string]guide {
	all := map[string]guide{}
	for _, group := range groups {
		maps.Copy(all, group)
	}
	return all
}
