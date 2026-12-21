package cli

// pageGuides are the guides of the commands that write pages and docs.
func pageGuides() map[string]guide {
	return map[string]guide{
		"dashboard": {
			prints: "the path of the page; pmo never opens it",
			examples: []example{
				{line: "pmo dashboard", does: "write pmo.html, the page that shows the project to a person"},
				{line: "pmo dashboard --out page.html", does: "write the page to a file of your choice, which no command then keeps up to date"},
				{line: "pmo dashboard --i18n-keys", does: "print the English catalog of the page as JSON, to translate it; it needs no store"},
			},
			see: []string{"pmo summary", "pmo render --help"},
		},
		"render": {
			prints: "one line for each file it wrote, renamed or removed, as wrote  <file>, and a line that counts the files left as they were",
			exits:  "4 with --check, when a doc is out of date",
			examples: []example{
				{line: "pmo render", does: "write every doc of the project that its items ask for"},
				{line: "pmo render --check", does: "write nothing, name each doc that is out of date, and exit 4 when there is one"},
			},
			see: []string{"pmo docs", "pmo help doc", "pmo import --help"},
		},
		"docs": {
			prints: "one line for each doc: its file, whether it is written, and why; with --unmanaged, the Markdown files that pmo does not write, one a line",
			examples: []example{
				{line: "pmo docs", does: "list the docs that pmo knows, and which are written"},
				{line: "pmo docs --unmanaged", does: "the Markdown files still to bring into pmo with import"},
				{line: "pmo docs --json", does: "the same as a list of {file, written, why, item}"},
			},
			see: []string{"pmo import --help", "pmo render --help"},
		},
		"uiux": {
			prints: "the design reference files and the prototype folder; the flags change them, in a store of version 2",
			examples: []example{
				{line: "pmo uiux", does: "list the design references and the prototype folder"},
				{line: "pmo uiux --json", does: "the same as JSON, with base as an array"},
			},
			see: []string{"pmo attach --help", "pmo dashboard --help"},
		},
	}
}

// storeCheckGuides are the guides of the commands that look after what the store holds.
func storeCheckGuides() map[string]guide {
	return map[string]guide{
		"init": {
			prints: "one line for each thing it did; running it again changes nothing that is already right",
			examples: []example{
				{line: "pmo init", does: "start a new project in packed format 2 or keep the existing store, and set up git"},
				{line: "pmo init --json", does: "the same, with the result as JSON"},
			},
			see: []string{"pmo upgrade --help", "pmo help project"},
		},
		"check": {
			args:   "<id>... are the items to say what stands between each and done, each by its ID or its number; with none, check lists the problems of the store",
			prints: "with no ID, one line for each problem of the store. With IDs, <id>  <gap>  <other-id>  <title> for each gap, or <id>  ready when there is none. Open subwork is listed separately and does not change readiness. --delivery separates direct and wider results, with one path per item. The text is cut at 8 KB, and --page and --whole print past it",
			exits:  "4 for a store problem or a direct gap. With --delivery this includes unmet conditions, evidence needing review and incomplete history",
			examples: []example{
				{line: "pmo check", does: "list the problems of the store; reminders go to stderr"},
				{line: "pmo check <id> <id>", does: "what stands between each item and done: blockers, checks that did not pass, a missing proof"},
				{line: "pmo check <id> --delivery --full", does: "trace required work, checks and proof through verified items. Watches and ordinary subwork are observations only"},
				{line: "pmo check --reminders", does: "print reminders on stdout (cut at 8 KB; --whole prints all); exits 0 whatever the store holds"},
			},
			see: []string{"pmo help ready", "pmo set --help", "pmo conflicts"},
		},
		"conflicts": {
			prints: "the original conflicts from git until the store is staged, regardless of working-tree edits: which side is which, then each conflict with its item and the values of both sides; one line when there is none; it exits 0 also when it lists conflicts",
			examples: []example{
				{line: "pmo conflicts", does: "list what both sides changed, after a merge or a rebase stopped on the store"},
				{line: "pmo conflicts --json", does: "the same as JSON, for a script"},
			},
			see: []string{"pmo set --help", "pmo edit --help", "pmo render --help"},
		},
	}
}

// storeFileGuides are the guides of the commands that put the store file in text and back.
func storeFileGuides() map[string]guide {
	return map[string]guide{
		"upgrade": {
			prints: "what it did, one line each: the change of the format and the form, the steps moved, the size of the file before and after; on a store that is current, one line that says nothing changed",
			examples: []example{
				{line: "pmo upgrade", does: "change the store to the newest format, packed, in one step; every clone then needs a pmo that reads it"},
				{line: "pmo upgrade --json", does: "the same, with the result as JSON"},
			},
			see: []string{"pmo version", "pmo init --help"},
		},
		"text": {
			args:   "<file> is a store file to print instead of the store, such as project.pmo; it needs no store",
			prints: "the store in text form, as it is when it is text, or as version 2 when it is packed",
			examples: []example{
				{line: "pmo text", does: "print the store as text, to read it, diff it or repair it"},
				{line: "pmo text project.pmo", does: "print a store file as text, whatever its form"},
			},
			see: []string{"pmo replace --help", "pmo upgrade --help"},
		},
		"replace": {
			args:   "<file> is a store file, as text or packed, to put in place of the content of the store",
			prints: "replaced the content of project.pmo with <file>: the count of items added, changed and removed",
			examples: []example{
				{line: "pmo replace project.pmo --dry-run", does: "make every check of the change, print the counts, and write nothing"},
			},
			see: []string{"pmo text --help", "pmo check"},
		},
	}
}

// storeToolGuides are the guides of the commands that name the program and its skills.
func storeToolGuides() map[string]guide {
	return map[string]guide{
		"version": {
			prints: "pmo <version>  formats <versions>  packed <layout>",
			examples: []example{
				{line: "pmo version", does: "the version of pmo and of the formats it reads"},
				{line: "pmo version --json", does: "the same, with the path, format and form of the store when one is found"},
			},
			see: []string{"pmo upgrade --help", "pmo skills"},
		},
		"skills": {
			args:   "install writes the skills; <agent>... after it name the agents to write them for, and with none every agent found on the machine; with no word, skills only lists",
			prints: "one line for each agent: its name, the folder of its skills and its state; with install, one line for each file written and each agent left alone",
			examples: []example{
				{line: "pmo skills", does: "list what each coding agent holds of the skills of pmo"},
				{line: "pmo skills install --dry-run", does: "print what an install would write, and write nothing"},
				{line: "pmo skills install codex --dry-run", does: "the same for one agent"},
			},
			see: []string{"pmo version", "pmo help project"},
		},
	}
}
