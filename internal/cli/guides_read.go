package cli

// readShowGuides are the guides of the commands that print items, one by one or as a list.
func readShowGuides() map[string]guide {
	return map[string]guide{
		"show": {
			args:   "<id>... are the items to print, each by its ID or its number, or by its title when no ID fits; one that fails prints nothing",
			prints: "each item in full, with an empty line between two: its ID, number, kind, title, status, the derived facts that apply to it, links in both directions, children, its context and body; the text is cut at 8 KB, and --page and --whole print past it",
			examples: []example{
				{line: "pmo show <id>", does: "the first read of an item you take up: what it is, what owns it, binds it and holds it back, and its checks, in one call"},
				{line: "pmo show <id> <id> --select status,proof,owner", does: "read a few fields and derived facts of several items in one call"},
				{line: "pmo show <checkpoint> --whole", does: "print an item whole, past the cut of 8 KB"},
			},
			see: []string{"pmo list --help", "pmo tree --help", "pmo check <id>"},
		},
		"list": {
			args:   "<kind>... keep the items of these kinds, the same as --kind",
			prints: "one line for each item, <id>  <number>  <status>  <priority>  <kind>  <title>, in tree order, or in the order of the work of a checkpoint",
			examples: []example{
				{line: "pmo list --open --kind task", does: "the tasks that are not done and not put away"},
				{line: "pmo list --checkpoint <checkpoint> --subwork --open", does: "the open work of a checkpoint, with the subwork under what it delivers; pmo check <checkpoint> names all that stands between it and done, an eval that has not passed among it"},
				{line: "pmo list --unplanned --open", does: "the open work that no checkpoint delivers, directly or through an item above it"},
			},
			see: []string{"pmo tree --help", "pmo show --help", "pmo help subwork"},
		},
		"tree": {
			args:   "<kind> keeps the items of that kind, and several kinds print each tree; a word that is the ID of an item prints that branch",
			prints: "an outline, one line for each item: its status mark, number, title, summary and ID; a checkpoint also says how many of the items it delivers are verified",
			examples: []example{
				{line: "pmo tree --open --titles", does: "the open items as an outline of titles and IDs"},
				{line: "pmo tree <feature>", does: "one branch of the outline, named by its ID"},
				{line: "pmo tree checkpoint --by sequence", does: "the checkpoints of every module in the order that their waits set"},
			},
			see: []string{"pmo list --help", "pmo help checkpoint", "pmo show --help"},
		},
		"find": {
			args:   "<text> is what to look for, one argument, in quotes when it has spaces",
			prints: "two lines for each item found, best first: <id>  <kind>  <title>, and the place in the text where the words stand; finding nothing is not a failure",
			examples: []example{
				{line: "pmo find <text>", does: "search titles, summaries, bodies and notes"},
				{line: "pmo find <text> --kind task --limit 5", does: "keep one kind, and the first 5 items found"},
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
			prints: "one line for each change, newest first: <date>  <commit>  <change>; what is not committed yet comes first as now  -  <change>; git keeps the history, so a store outside git fails",
			examples: []example{
				{line: "pmo history <id>", does: "what changed in an item, newest first"},
				{line: "pmo history <id> --limit 5", does: "the last 5 changes of an item"},
			},
			see: []string{"pmo diff --help", "pmo show <id>"},
		},
		"diff": {
			args:   "<from> and <to> are commits, or anything that git takes as one; <from> is HEAD when it is not given, and <to> is the working tree",
			prints: "one line for each change of the plan: + <id>  <kind>  <title> for an item added, - for one removed, and ~ <id>  <change> for each change of an item; no difference prints nothing; a store outside git fails",
			examples: []example{
				{line: "pmo diff", does: "what changed in the plan since the last commit"},
				{line: "pmo diff HEAD~1 HEAD", does: "what the last commit changed in the plan"},
			},
			see: []string{"pmo history --help", "pmo summary"},
		},
		"board": {
			args:   "<kind>... keep the items of these kinds; with none, every kind that has a status but checkpoint",
			prints: "one block for each status that has items, in the order of the pipeline, headed by its mark, status and count, with <id>  <priority>  <title> for each item under it",
			examples: []example{
				{line: "pmo board", does: "the items by stage"},
				{line: "pmo board task --by priority", does: "the tasks by stage, each stage split by priority"},
				{line: "pmo board --in <feature> --all", does: "the items under one item, with the closed stages too"},
			},
			see: []string{"pmo list --help", "pmo help status"},
		},
	}
}

// readStandGuides are the guides of the commands that say where the project stands.
func readStandGuides() map[string]guide {
	return map[string]guide{
		"summary": {
			prints: "where the project stands, in a few lines for each module: the current checkpoint, the item that comes next, the counts of items, what is missing, and the open P0 and P1 items; the text is cut at 8 KB, and --page and --whole print past it",
			examples: []example{
				{line: "pmo summary", does: "where the project stands"},
				{line: "pmo summary --in <module>", does: "where one module stands"},
				{line: "pmo summary --whole", does: "every open P0 and P1 item, not the first 5 of each module"},
			},
			see: []string{"pmo inbox", "pmo tree --help", "pmo help next"},
		},
		"inbox": {
			prints: "what needs attention, in sections: blocking questions, halted items and missed evals, items building or claimed, notes, unplanned work and recent changes; nothing needs attention when all are empty",
			examples: []example{
				{line: "pmo inbox", does: "what needs attention or review"},
				{line: "pmo inbox --since 7d", does: "the recent changes of the last 7 days"},
				{line: "pmo inbox --in <module>", does: "the inbox of one module"},
			},
			see: []string{"pmo summary", "pmo check --help"},
		},
	}
}

// readCountGuides are the guides of the commands that count and group.
func readCountGuides() map[string]guide {
	return map[string]guide{
		"matrix": {
			prints: "the open leaf features as a grid of class against effort, the IDs in each cell; a feature with no effort stands in a last column",
			examples: []example{
				{line: "pmo matrix", does: "what is worth much and costs little, at a glance"},
				{line: "pmo matrix --in <module>", does: "the grid of one module"},
			},
			see: []string{"pmo help class", "pmo help effort"},
		},
		"tags": {
			prints: "every tag, most used first, with its count by kind, the tags of the preset it overlaps and the ones it is near; a last line counts the single-use tags, the near pairs and the open work with no tag",
			examples: []example{
				{line: "pmo tags", does: "every tag with its counts"},
				{line: "pmo tags --audit", does: "only the tags to look at: single-use, near-duplicate or overlapping"},
				{line: "pmo tags --kind task --open", does: "count the tags of the open tasks"},
			},
			see: []string{"pmo tag --help", "pmo untag --help", "pmo help tag"},
		},
	}
}
