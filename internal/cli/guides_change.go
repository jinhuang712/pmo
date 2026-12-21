package cli

// changeItemGuides are the guides of the commands that make an item and change what it holds.
func changeItemGuides() map[string]guide {
	return map[string]guide{
		"add": {
			args:   "<kind> is a kind of item, such as feature, task, issue or decision (pmo help terms lists them); quote a title with spaces. After it, <field>=<value> words set fields. Put -- before literal title text such as status=ok",
			prints: "<id>  <status>  <title> of the new item",
			examples: []example{
				{line: "pmo add task <title> --in <feature>", does: "add a task under a feature, with the first status"},
				{line: "pmo add issue <title> --class todo priority=P2", does: "add an issue and set its fields in the same step"},
				{line: "pmo add feature <title> --id <id> --status agreed", does: "add a feature with the ID you choose, at a status of your own"},
			},
			see: []string{"pmo help terms", "pmo plan --help", "pmo set --help"},
		},
		"set": {
			args:   "<id> is the item, by its ID or its number; after it, <field>=<value> words change fields (title, summary, status, proof, note, priority, class, effort, target, value, result, path, scope, on, kind), and an empty value removes one. --body replaces the body and --append adds to its end; both take inline text, - for stdin or @<file>. Use -- note=@example for a literal leading @",
			prints: "<id>  <status>  <title>; parent= alone moves the item and prints the line of move",
			examples: []example{
				{line: "pmo set <id> status=verified proof=<test>", does: "mark an item verified, with what proved it"},
				{line: "pmo set <id> summary=Short priority=P1", does: "change two fields in one step"},
				{line: "pmo set <id> --body -", does: "replace the body with the text on stdin", stdin: "the new body\n"},
				{line: "pmo set <id> --append Follow-up", does: "append a paragraph to the end of the body"},
			},
			see: []string{"pmo help status", "pmo edit --help", "pmo check <id>"},
		},
		"edit": {
			args:   "<id> is the item whose body changes; --old is the text to replace, which must stand in one place of the body, and --new the text that takes its place; - reads either from stdin and @<file> from a file",
			prints: "<id>  <title>",
			examples: []example{
				{line: "pmo edit <id> --old hello --new goodbye", does: "replace the one place of the body where the old text stands"},
				{line: "pmo edit <id> --old hello --new goodbye --dry-run", does: "make every check of the change and write nothing"},
			},
			see: []string{"pmo set --help", "pmo show <id> --select body"},
		},
		"import": {
			args:   "<file> is a Markdown file, named from the folder the command runs in",
			prints: "<id>  <n> sections  <path> of the new doc",
			examples: []example{
				{line: "pmo import <file>", does: "make a doc of a Markdown file, one section for each heading, its ID made from the file name"},
				{line: "pmo import <file> --id <id> --in <module>", does: "give the doc an ID, and put it under a module"},
				{line: "pmo import <file> --dry-run", does: "make the doc in memory and write nothing"},
			},
			see: []string{"pmo help doc", "pmo docs --unmanaged", "pmo render --help"},
		},
	}
}

// changeWhereGuides are the guides of the commands that change where an item sits and in which checkpoint.
func changeWhereGuides() map[string]guide {
	return map[string]guide{
		"plan": {
			args:   "<id>... are the items to put in the checkpoint, each by its ID or its number, in the order they are to take there",
			prints: "one line for each item, <id>  <checkpoint>  <title>. With --changes, <id>  <was> -> <checkpoint>  changed|unchanged  <title>. Inherited work names its ancestor. Additional rows say which other steps changed and where",
			examples: []example{
				{line: "pmo plan <feature> --in <checkpoint>", does: "make a checkpoint deliver a feature; a lone item planned into an empty checkpoint takes first place, while other work new to a checkpoint with no place comes last with no order yet"},
				{line: "pmo plan <id> --in <checkpoint> --changes", does: "say where each item was, and whether the plan changed its place, so that a move and a plan that changed nothing differ"},
				{line: "pmo plan <id> <id> --in <checkpoint> --first", does: "put two items first in the work of a checkpoint, in this order"},
				{line: "pmo plan <id> --after <feature>", does: "put an item right after another, in the checkpoint that delivers that one"},
			},
			see: []string{"pmo help checkpoint", "pmo list --from <checkpoint> --follow owns --depth 1 --select owner_via", "pmo unlink --help"},
		},
		"rename": {
			args:   "<id> is the item; <new-id> is its new ID, a short phrase in lowercase",
			prints: "<old-id> -> <new-id>  <title>",
			examples: []example{
				{line: "pmo rename <id> <new-id>", does: "give an item a new ID; every link and reference to it follows, and the old ID still finds it"},
				{line: "pmo rename <id> <new-id> --forget", does: "keep no former ID, for an item that no other clone has seen"},
			},
			see: []string{"pmo help id", "pmo merge --help"},
		},
		"move": {
			args:   "<id> is the item to move; the flags say where: a parent, the top, and a place among its siblings",
			prints: "<id>  <number>  <title> with the new number of the item",
			examples: []example{
				{line: "pmo move <id> --in <feature>", does: "put an item under another one"},
				{line: "pmo move <id> --after <id>", does: "put an item right after a sibling"},
				{line: "pmo move <id> --root", does: "take an item out of its parent, to the top"},
			},
			see: []string{"pmo order --help", "pmo plan --help", "pmo help parent"},
		},
		"order": {
			args:   "<id>... are two or more siblings under one parent, in the order they are to take",
			prints: "the IDs in their new order, on one line",
			examples: []example{
				{line: "pmo order <id> <id>", does: "put two siblings in this order; siblings not named keep their slots"},
				{line: "pmo order <id> <id> --dry-run", does: "make every check of the change and write nothing"},
			},
			see: []string{"pmo move --help", "pmo plan --help"},
		},
	}
}

// changeLinkGuides are the guides of the commands that tie items together and fold them.
func changeLinkGuides() map[string]guide {
	return map[string]guide{
		"link": {
			args:   "<id> <type> <id> are the item, the type of the relation and the item it points at; a type may be named from the other end, as show prints it; a fourth word result=, trigger= or step= sets a value of the link in a store of version 2",
			prints: "<id> <type> <id>, and a value given as  <key>=<value>",
			examples: []example{
				{line: "pmo link <id> <type> <id>", does: "add a relation; adding one that exists changes nothing"},
				{line: "pmo link <checkpoint> must-pass <taskset>", does: "make a checkpoint need a taskset to pass"},
				{line: "pmo link <feature> shaped-by <decision>", does: "name a type from its other end: this adds that the decision shapes the feature"},
			},
			see: []string{"pmo unlink --help", "pmo help link", "pmo help blocked-by"},
		},
		"unlink": {
			args:   "<id> <type> <id> are the item, the type of the relation and the item it points at, as link takes them",
			prints: "<id> <type> <id>",
			examples: []example{
				{line: "pmo unlink <id> <type> <id>", does: "remove a relation; removing one that does not exist changes nothing, and a wait that no link makes, by place or by what a release ships, stays, which stderr says"},
				{line: "pmo unlink <checkpoint> delivers <id>", does: "take an item out of a checkpoint, and out of its order"},
			},
			see: []string{"pmo link --help", "pmo plan --help"},
		},
		"merge": {
			args:   "<from> is the item that goes, and --into names the item that keeps its children, links, tags, files and body",
			prints: "merged <from> into <to>  <title>",
			examples: []example{
				{line: "pmo merge <id> --into <id>", does: "fold one item into another; every link and reference follows, and the old ID still finds it"},
				{line: "pmo merge <id> --into <id> --dry-run", does: "make every check of the merge and write nothing"},
			},
			see: []string{"pmo rename --help", "pmo rm --help"},
		},
	}
}

// changeLabelGuides are the guides of the commands that tag items and hang files on them.
func changeLabelGuides() map[string]guide {
	return map[string]guide{
		"tag": {
			args:   "<id> is the item and <tag>... are the tags to add; --rename <old> <new> renames a tag in every item, and --into <new> <old>... merges tags into one",
			prints: "<id>  <tags in order> for each changed item",
			examples: []example{
				{line: "pmo tag <id> <tag> sync", does: "add two tags to an item; adding one it has changes nothing"},
				{line: "pmo tag --rename <tag> synced", does: "rename a tag in every item"},
				{line: "pmo tag --into merged <tag>", does: "merge one or more tags into a new one"},
			},
			see: []string{"pmo untag --help", "pmo list --by tag,kind --count --sort -count", "pmo check"},
		},
		"untag": {
			args:   "<id> is the item and <tag>... are the tags to take off; --all clears every tag of the item, and --everywhere takes the named tags off every item",
			prints: "<id>  <tags in order> for each changed item",
			examples: []example{
				{line: "pmo untag <id> <tag>", does: "take a tag off an item"},
				{line: "pmo untag <id> --all", does: "clear every tag of an item"},
				{line: "pmo untag --everywhere <tag>", does: "drop a tag from every item"},
			},
			see: []string{"pmo tag --help", "pmo list --by tag,kind --count --sort -count"},
		},
		"attach": {
			args:   "<id> is the item and <file>... are existing files, named from the folder the command runs in; each must lie under the folder of the store",
			prints: "<id>  <files in order>, with the role in parentheses after a typed file",
			examples: []example{
				{line: "pmo attach <id> <file>", does: "hang a file on an item"},
				{line: "pmo attach <id> <file> --dry-run", does: "make every check and write nothing; --role prototype, built or exploration types a file, in a store of version 2"},
			},
			see: []string{"pmo detach --help", "pmo help file"},
		},
		"detach": {
			args:   "<id> is the item and <file>... are the files to take off, as named when attached",
			prints: "<id>  <files in order> that are left",
			examples: []example{
				{line: "pmo detach <id> <file>", does: "take a file off an item, also when the file is gone"},
			},
			see: []string{"pmo attach --help", "pmo show <id>"},
		},
	}
}

// changeBulkGuides are the guides of the commands that remove items and run many commands at once.
func changeBulkGuides() map[string]guide {
	return map[string]guide{
		"rm": {
			args:   "<id> is the item to remove",
			prints: "removed <id>  <title>",
			examples: []example{
				{line: "pmo rm <id>", does: "remove an item; it is refused while it has children or while another item links or refers to it"},
				{line: "pmo rm <id> --unlink", does: "cut the links of an item first, then remove it"},
				{line: "pmo rm <id> --dry-run", does: "make every check of the removal and write nothing"},
			},
			see: []string{"pmo merge --help", "pmo unlink --help"},
		},
		"batch": {
			prints: "the line that each command would print, in order; when one fails nothing is written, and stdout is the failure line alone, with the number of the line of the batch",
			examples: []example{
				{line: "pmo batch", does: "run several commands in one step, one a line and written as without the word pmo", stdin: "add task First --id first\nset first status=building\n"},
				{line: "pmo batch --dry-run", does: "make the whole batch in memory and write nothing", stdin: "add task First --id first\ntag first sync\n"},
				{line: "pmo batch --jsonl", does: "one JSON object a line, for a body of several lines or one with quotes", stdin: "{\"cmd\":\"add\",\"args\":[\"issue\",\"The edge case\",\"--id\",\"edge\"],\"body\":\"Line one.\\n\\nLine two.\"}\n"},
			},
			see: []string{"pmo add --help", "pmo set --help"},
		},
	}
}
