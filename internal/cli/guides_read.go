package cli

// readShowGuides are the guides of the commands that print items, one by one or as a list.
func readShowGuides() map[string]guide {
	return map[string]guide{
		"show": {
			args:   "<id>... names the items to print by full ID, former ID, unique ID prefix or, when no ID fits, title. Tree numbers are for display. If one reference fails, no item is printed.",
			prints: "each item in full, with an empty line between two: its ID, number, kind, title, status, the derived facts that apply to it, links in both directions, children, its context and body; --bone prints each part as its size and first line so one part can be read whole with --select and --whole; the text is cut at 8 KB, and --page and --whole print past it",
			examples: []example{
				{line: "pmo show <id>", does: "the first read of an item you take up: what it is, what owns it, binds it and holds it back, and its checks, in one call"},
				{line: "pmo show <id> --bone", does: "print a skeleton of each part (size and first line) before reading one part whole with --select and --whole"},
				{line: "pmo show <id> --at HEAD~1", does: "read the item and its context as that git commit left them"},
				{line: "pmo show <id> <id> --select status,proof,owner", does: "read a few fields and derived facts of several items in one call"},
				{line: "pmo show <checkpoint> --whole", does: "print an item whole, past the cut of 8 KB"},
			},
			see: []string{"pmo list --help", "pmo tree --help", "pmo check <id>"},
		},
		"list": {
			args:   "<kind>... keep the items of these kinds, the same as --kind",
			prints: "one line for each item, <id>  <number>  <status>  <priority>  <kind>  <title>, in tree order, or in the order a walk reaches them; the text is cut at 8 KB, and --page and --whole print past it",
			examples: []example{
				{line: "pmo list --open --kind task", does: "the tasks that are not done and not put away"},
				{line: "pmo list --from <checkpoint> --follow owns --depth 1 --open --select owner_via", does: "the open work of a checkpoint, with the work under what it delivers; pmo check <checkpoint> names all that stands between it and done, an eval that has not passed among it"},
				{line: "pmo list --open --schedulable true --owner :none", does: "the open work that no checkpoint delivers, directly or through an item above it"},
				{line: "pmo list checkpoint --open --by road_depth --select module", does: "the open checkpoints of every module in the order that their waits set"},
			},
			see: []string{"pmo tree --help", "pmo show --help", "pmo help subwork"},
		},
		"tree": {
			args:   "<kind> keeps the items of that kind, and several kinds print each tree; a word that is the ID of an item prints that branch",
			prints: "an outline, one line for each item: its status mark, number, title, summary and ID; a checkpoint also says how many of the items it delivers are verified",
			examples: []example{
				{line: "pmo tree --open --titles", does: "the open items as an outline of titles and IDs"},
				{line: "pmo tree <feature>", does: "one branch of the outline, named by its ID"},
				{line: "pmo tree --from <checkpoint> --follow waits-for --reduce", does: "what a checkpoint waits for, step by step, each wait drawn once"},
			},
			see: []string{"pmo list --help", "pmo help checkpoint", "pmo show --help"},
		},
		"find": {
			args:   "<text> is what to look for, one argument, in quotes when it has spaces",
			prints: "two lines for each item found, best first: <id>  <kind>  <title>, and the place in the text where the words stand; finding nothing is not a failure",
			examples: []example{
				{line: "pmo find <text>", does: "search titles, summaries, bodies and notes"},
				{line: "pmo find <text> --kind task --limit 5", does: "keep one kind, and the first 5 items found"},
				{line: "pmo find <text> --whole", does: "print every matching hit instead of the default 20"},
			},
			see: []string{"pmo list --help", "pmo show --help"},
		},
	}
}

// readChangeGuides are the guides of the commands that read what changed and how the work stands.
func readChangeGuides() map[string]guide {
	return map[string]guide{
		"history": {
			args:   "<id> is the item, also one that is gone or was renamed",
			prints: "one line for each change, newest first: <date>  <commit>  <change>. Uncommitted changes come first as now  -  <change>. Merges show the earlier and current assignments. Results on required checks name the link. A store outside git fails",
			examples: []example{
				{line: "pmo history <id>", does: "what changed in an item, newest first"},
				{line: "pmo history <id> --limit 5", does: "the last 5 changes of an item"},
			},
			see: []string{"pmo diff --help", "pmo show <id>"},
		},
		"diff": {
			args:   "<from> and <to> are commits, or anything that git takes as one; omitting <from> uses HEAD (an empty store on an unborn branch), and omitting <to> uses the working tree",
			prints: "one line for each change of the plan: + <id>  <kind>  <title> for an item added, - for one removed, and ~ <id>  <change> for each change, including merged assignments and results on individual links. No difference prints nothing. A store outside git fails",
			examples: []example{
				{line: "pmo diff", does: "what changed in the plan since the last commit"},
				{line: "pmo diff HEAD~1 HEAD", does: "what the last commit changed in the plan"},
			},
			see: []string{"pmo history --help", "pmo summary"},
		},
	}
}

// readStandGuides are the guides of the commands that say where the project stands.
func readStandGuides() map[string]guide {
	return map[string]guide{
		"summary": {
			prints: "where the project stands, in a few lines for each module: the current checkpoint, planned order, next work, assignment conflicts, claims to verify, outstanding subwork, verified items with direct gaps, what needs attention, counts, missing fields and the open P0 and P1 items. The text is cut at 8 KB. Use --page or --whole to read further",
			examples: []example{
				{line: "pmo summary", does: "where the project stands"},
				{line: "pmo summary --in <module>", does: "where one module stands"},
				{line: "pmo summary --whole", does: "every open P0 and P1 item, not the first 5 of each module"},
			},
			see: []string{"pmo list --help", "pmo tree --help", "pmo help next"},
		},
	}
}
