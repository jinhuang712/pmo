package preset

// The terms of the kinds: the project and its modules, work, the road, goals, knowledge and docs.

var projectTerms = []Term{
	{
		Name: "project", Group: "project", Fact: Recorded, Source: "the file project.pmo",
		Means:    "everything pmo knows of one repository: its items, their links and its settings, in one file next to the code",
		Not:      "a module, which is one part of a project; a project has one store and any number of modules",
		Commands: []string{"pmo init", "pmo summary", "pmo check"},
		Stored:   "project.pmo: the line pmo 1 or pmo 2, then settings such as leave: CLAUDE.md, then one == <id> block for each item\npacked, the file is binary, and pmo text prints it in this form",
	},
	{
		Name: "module", Group: "project", Fact: Recorded, Source: "the kind module",
		Means:    "a part of the project with a responsibility of its own: it holds its items, numbers them from 1 and has a folder for its docs",
		Not:      "a tag, which labels items across modules and holds none; a feature group, which is a feature with features under it",
		Commands: []string{"pmo add module <title> --path <folder>", "pmo add feature <title> --in <module>", "pmo list --module <module>"},
		Stored:   "== app\nkind: module\ntitle: App\nrank: a\npath: docs/app",
	},
	{
		Name: "item", Group: "project", Fact: Recorded, Source: "one == <id> block of the store",
		Means:    "one record with an ID of its own: a feature, a checkpoint, a decision or one of any other kind",
		Not:      "a link, which joins two items and has no ID; a field, which is one part of an item",
		Commands: []string{"pmo add <kind> <title>", "pmo show <id>", "pmo rm <id>"},
		Stored:   "== <id>\nkind: <kind>\ntitle: <title>\nrank: <rank>",
	},
	{
		Name: "card", Group: "project", Fact: Derived, Source: "a view: a line of a list or a tree, or a card of the page",
		Means:    "one appearance of an item in a view, in the context the view shows, such as under the checkpoint that delivers it or among the work a blocker holds up",
		Not:      "an item of its own: a change to a card changes its item and shows on every card of it, and a fact of one relation, such as the result of a taskset for one checkpoint, is written on that link",
		Commands: []string{"pmo list --open --by status", "pmo set <id> title=<title>", "pmo show <id>"},
		Stored:   "nothing: a view reads the item and its links",
	},
}

var workTerms = []Term{
	{
		Name: "feature", Group: "work", Fact: Recorded, Source: "the kind feature",
		Means:    "a capability the product offers, or a group of them",
		Not:      "putting a misleading help line right gives back what was meant and adds no capability: an issue, or a bug",
		Commands: []string{"pmo add feature <title> --class must-have --effort M", "pmo list --kind feature --open", "pmo list feature --open --schedulable true --by class,effort"},
		Stored:   "== offline-drafts\nkind: feature\ntitle: Offline drafts\nstatus: agreed\nclass: must-have\neffort: M\nrank: c",
	},
	{
		Name: "story", Group: "work", Fact: Recorded, Source: "the kind story, and its covers links, whose step is a value of version 2",
		Means:    "a flow a user goes through, step by step, across features and screens",
		Not:      "a feature, which is one capability; a screen, which is what is seen in one place",
		Commands: []string{"pmo add story <title>", "pmo link <story> covers <feature> step=a"},
		Stored:   "== first-visit\nkind: story\ntitle: First visit\nstatus: idea\nrank: a\nlink: covers sign-up step=a",
	},
	{
		Name: "screen", Group: "work", Fact: Recorded, Source: "the kind screen; its class says screen, part, menu or state; a role of its files needs version 2",
		Means:    "what a person sees in one place, or a part, a menu or a state of it, with the pictures drawn for it",
		Not:      "a feature, which says what the product does; a screen shows it; no work of its own: a checkpoint plans one only by delivering it, so an open screen that no checkpoint delivers is not unplanned, and a part of a delivered screen is not subwork, though the walk along owns lists a screen under delivered work, with what it comes through",
		Commands: []string{"pmo add screen <title> --class screen", "pmo attach <screen> <file> --role prototype", "pmo link <screen> draws <feature>"},
		Stored:   "== roadmap\nkind: screen\ntitle: Roadmap\nstatus: verified\nclass: screen\nrank: a\nfile: design/screens/roadmap.jpg role=prototype\nlink: draws html-page",
	},
	{
		Name: "issue", Group: "work", Fact: Recorded, Source: "the kind issue; its class says who it waits for: discussion for a person, who has a choice to make, a look to take or a run to do that no agent can, todo for an agent",
		Means:    "work that stands alone and adds no capability: a correction, a small to-do, a chore or a question",
		Not:      "a new capability, however small, is a feature; a step of a feature's work is a task under it",
		Commands: []string{"pmo add issue <title> --class todo", "pmo list --kind issue --open"},
		Stored:   "== flaky-merge-test\nkind: issue\ntitle: The merge test fails now and then\nstatus: idea\nclass: todo\nrank: b",
	},
	{
		Name: "bug", Group: "work", Fact: Recorded, Source: "the kind bug",
		Means:    "behaviour that departs from what was meant or written down",
		Not:      "a capability that was never built is a feature; tidying code that works is an issue",
		Commands: []string{"pmo add bug <title> --priority P1", "pmo set <id> status=verified proof=<test>"},
		Stored:   "== select-error-after-write\nkind: bug\ntitle: A misspelt JSON output field reports failure after deleting the item\nstatus: verified\nproof: TestAMisspeltSelectOfAWriteLeavesEverythingAsItWas\npriority: P1\nrank: x",
	},
	{
		Name: "task", Group: "work", Fact: Recorded, Source: "the kind task",
		Means:    "a step of work that a change needs and no user sees on its own, such as building an eval or a rehearsal",
		Not:      "work a user sees is a feature, an issue or a bug; a task has no class",
		Commands: []string{"pmo add task <title> --in <feature>"},
		Stored:   "== rehearse-candidate\nkind: task\ntitle: Rehearse the candidate in a scratch clone\nstatus: agreed\nparent: ready-for-release\nrank: a",
	},
}

var roadTerms = []Term{
	{
		Name: "checkpoint", Group: "road", Fact: Recorded, Source: "the kind checkpoint; its delivers links name its work",
		Means:    "a point on the road: work delivered together, reached when all of it is verified and its checks pass",
		Not:      "a milestone, which delivers nothing and marks what the project can do; a release, which is what people install",
		Commands: []string{"pmo add checkpoint <title>", "pmo plan <id> --in <checkpoint>", "pmo check <checkpoint>"},
		Stored:   "== writes-preserve-work\nkind: checkpoint\ntitle: An agent can trust a failed write and a clean merge\nstatus: verified\nrank: zzt\nlink: delivers rename-add-merge-collision step=i\nlink: must-pass repo-seven-checks result=met",
	},
	{
		Name: "milestone", Group: "road", Fact: Recorded, Source: "the kind milestone, its place on its road, and its waits-for links",
		Means:    "a bar across the road that says what the project can do once the points before it are reached, and a gate on that road: by its place it waits for every checkpoint and milestone before it, and every checkpoint and milestone after it waits for it; it also waits for what its waits-for links name",
		Not:      "a checkpoint, which delivers work; a milestone delivers none, and waits; nor a gate on another road, whose points wait for it only by a link",
		Commands: []string{"pmo add milestone <title>", "pmo link <milestone> waits-for <checkpoint>"},
		Stored:   "== confident-first-change\nkind: milestone\ntitle: An agent can make a first change safely\nstatus: idea\nrank: m\nlink: waits-for writes-preserve-work",
	},
	{
		Name: "release", Group: "road", Fact: Recorded, Source: "the kind release, and its ships links",
		Means:    "a version people can install, and the checkpoints it ships",
		Not:      "a milestone, which marks what the project can do whether or not a version went out",
		Commands: []string{"pmo add release <title> --id <id>", "pmo link <release> ships <checkpoint>"},
		Stored:   "== v0-1-17\nkind: release\ntitle: v0.1.17\nstatus: verified\nproof: git tag v0.1.17; the seven checks passed in a clone standing on the tag\nrank: s\nlink: ships writes-preserve-work",
	},
}

var goalTerms = []Term{
	{
		Name: "objective", Group: "goals", Fact: Recorded, Source: "the kind objective, with its evals under it",
		Means:    "what the project wants to be true, said in words",
		Not:      "an eval, which puts a target on it; a feature, which is one way to get there",
		Commands: []string{"pmo add objective <title>", "pmo add eval <title> --in <objective> --target <target>"},
		Stored:   "== obj-single-source-truth\nkind: objective\ntitle: Every fact is kept once and stays true\nrank: b",
	},
	{
		Name: "eval", Group: "goals", Fact: Recorded, Source: "the kind eval: its target, its value and its result",
		Means:    "a check with a target: what must hold, what it came to the last time, and whether that passes",
		Not:      "a test, which is a proof an eval or an item names; a taskset, which is what an eval is run with",
		Commands: []string{"pmo add eval <title> --target <target>", "pmo set <eval> value=<value> result=met proof=<run>", "pmo link <checkpoint> must-pass <eval>"},
		Stored:   "== eval-check-suite-speed\nkind: eval\ntitle: The seven checks pass in under a minute\nproof: the seven checks one by one after go clean -testcache\nclass: benchmark\ntarget: all 7 checks finish in <= 60 s\nvalue: 35 s\nresult: met\nparent: obj-frictionless-delivery\nrank: c",
	},
	{
		Name: "requirement", Group: "goals", Fact: Recorded, Source: "no kind: a feature or a story says it, and an eval puts a target on it",
		Means:    "what must be true for the people who use the product",
		Not:      "its implementation, the code: an item names that by its proof and its files, and a requirement needs no kind of its own",
		Commands: []string{"pmo add feature <title>", "pmo add story <title>", "pmo link <eval> checks <feature>"},
		Stored:   "== offline-drafts\nkind: feature\ntitle: Offline drafts\nsummary: a draft written while the network is down is kept\nrank: c",
	},
	{
		Name: "taskset", Group: "goals", Fact: Recorded, Source: "the kind taskset, and the kinds it stands for",
		Means:    "a run or a checklist used again and again, such as the seven checks or a review of the docs",
		Not:      "an eval, which states the target; a taskset is how one is run",
		Commands: []string{"pmo add taskset <title> --on checkpoint", "pmo link <checkpoint> must-pass <taskset>"},
		Stored:   "== repo-seven-checks\nkind: taskset\ntitle: Repository 7-check suite and packed e2e\non: checkpoint\non: release\nrank: a\nlink: serves eval-check-suite-speed",
	},
}

var knowledgeTerms = []Term{
	{
		Name: "decision", Group: "knowledge", Fact: Recorded, Source: "the kind decision, and its shapes links",
		Means:    "a choice that shapes what the product does, with its reason and the options left out",
		Not:      "a design, which is a rule later work must follow; a decision is the choice behind it; nor work: it is never done, so a checkpoint that delivers it is held back by nothing, and the work of deciding is an issue of class discussion",
		Commands: []string{"pmo add decision <title> --body @why.md", "pmo link <decision> shapes <item>"},
		Stored:   "== agents-run-pmo\nkind: decision\ntitle: Only agents run the pmo command\nrank: i\nlink: shapes quiet-atomic-cli\n---\nThe owner said it on 2026-12-08. A person reads the dashboard and the docs, and tells an agent what should change.",
	},
	{
		Name: "design", Group: "knowledge", Fact: Recorded, Source: "the kind design; a scope narrows where it applies",
		Means:    "a rule that all later work must follow, read in full before work starts",
		Not:      "a decision, which records one choice; a note, which binds nothing; nor work: it is never done, so a checkpoint or a release that asks for it, or an item it blocks, is held back by nothing",
		Commands: []string{"pmo add design <title> --scope internal/cli/", "pmo tree design --full", "pmo link <new> replaces <old>"},
		Stored:   "== quiet-atomic-cli\nkind: design\ntitle: A command does one whole thing and prints little\nrank: r\ntag: cli",
	},
	{
		Name: "assumption", Group: "knowledge", Fact: Recorded, Source: "a paragraph of the decision that rests on it, which starts **Premise.**",
		Means:    "a premise the work relies on that still needs evidence; it shapes what the decision shapes, and its evidence is linked to the decision with relates",
		Not:      "a decision, which is a choice made; an assumption is what the choice took to be true; nor a kind of its own, which it gets only when a query or a check needs its evidence tracked apart",
		Commands: []string{"pmo find Premise --kind decision", "pmo show <decision>", "pmo link <decision> relates <item>"},
		Stored:   "in the body of a decision, as a paragraph:\n**Premise.** A person never runs pmo: they read the dashboard and the docs, and talk to an agent.",
	},
}

var docTerms = []Term{
	{
		Name: "doc", Group: "docs", Fact: Recorded, Source: "the kind doc, and its path",
		Means:    "prose for readers outside the work, which pmo writes to the file at its path",
		Not:      "the plan, which pmo writes to no file and which is read with tree, list, show and the dashboard",
		Commands: []string{"pmo import <file>", "pmo add doc <title> --path <file>", "pmo render"},
		Stored:   "== cli\nkind: doc\ntitle: CLI\nrank: g\npath: CLI.md",
	},
	{
		Name: "section", Group: "docs", Fact: Recorded, Source: "the kind section",
		Means:    "a heading of a doc and the text under it",
		Not:      "a doc, which is a whole file",
		Commands: []string{"pmo add section <title> --in <doc>", "pmo edit <section> --old <text> --new <text>", "pmo show <section>"},
		Stored:   "== cli-pmo-batch\nkind: section\ntitle: `pmo batch`\nparent: cli\nrank: n\n---\n<the text under the heading>",
	},
	{
		Name: "page", Group: "docs", Fact: Recorded, Source: "the kind page, and its path",
		Means:    "a doc with no title heading, such as a README that opens with a banner",
		Not:      "a doc, whose title is written as its first heading",
		Commands: []string{"pmo import <file>", "pmo add page <title> --path <file>"},
		Stored:   "== readme\nkind: page\ntitle: README\nrank: a\npath: README.md",
	},
	{
		Name: "lead", Group: "docs", Fact: Recorded, Source: "the kind lead, one for each doc",
		Means:    "the text before the title of a doc, or the text a doc of the preset opens with",
		Not:      "a section, which has a heading",
		Commands: []string{"pmo add lead <title> --in <doc>"},
		Stored:   "== notes-lead\nkind: lead\ntitle: Lead\nparent: notes\nrank: a\n---\n<the text before the title>",
	},
}
