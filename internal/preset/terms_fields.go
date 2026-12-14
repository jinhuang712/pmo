package preset

// The terms of what sits on an item: its relations, its fields, and what pmo works out from them or leaves to judgement.

var relationTerms = []Term{
	{
		Name: "parent", Group: "relations", Fact: Recorded, Source: "the field parent",
		Means:    "the item an item sits under: a feature in its module, a task under its feature, a section in its doc",
		Not:      "a link, which relates two items without putting one inside the other",
		Commands: []string{"pmo add <kind> <title> --in <parent>", "pmo move <id> --in <parent>", "pmo tree"},
		Stored:   "parent: <id>",
	},
	{
		Name: "link", Group: "relations", Fact: Recorded, Source: "the field link: a type and the item it leads to",
		Means:    "a typed relation from one item to another, such as delivers, blocks or shapes, read from both ends",
		Not:      "a reference, which names an item inside a body and has no type",
		Commands: []string{"pmo link <id> <type> <id>", "pmo unlink <id> <type> <id>", "pmo show <id>"},
		Stored:   "link: blocks <id>\nlink: delivers <id> step=k (a value, in version 2)",
	},
	{
		Name: "reference", Group: "relations", Fact: Recorded, Source: "[[id]] in a body",
		Means:    "an item named inside a body, which pmo keeps whole when the item is renamed or merged",
		Not:      "a link, which has a type that views and checks act on",
		Commands: []string{"pmo set <id> --body @text.md", "pmo check"},
		Stored:   "See [[agents-run-pmo]] in the lines of a body",
	},
}

var fieldTerms = []Term{
	{
		Name: "id", Group: "fields", Fact: Recorded, Source: "the line == <id>, and was: for each former one",
		Means:    "the name that addresses an item; it changes only by a rename, which keeps the old one",
		Not:      "the number, such as 3.2, which is the place of the item in the tree and moves with it",
		Commands: []string{"pmo add <kind> <title> --id <id>", "pmo rename <id> <new-id>"},
		Stored:   "== <id>\nwas: <former-id>",
	},
	{
		Name: "title", Group: "fields", Fact: Recorded, Source: "the field title",
		Means:    "the name a reader sees",
		Not:      "the summary, which says what the item is in a few words",
		Commands: []string{"pmo set <id> title=<title>"},
		Stored:   "title: Offline drafts",
	},
	{
		Name: "summary", Group: "fields", Fact: Recorded, Source: "the field summary",
		Means:    "what the item is, in a few words after its title",
		Not:      "the body, which holds the detail",
		Commands: []string{"pmo set <id> summary=<text>"},
		Stored:   "summary: write while the network is down",
	},
	{
		Name: "body", Group: "fields", Fact: Recorded, Source: "the lines after --- at the end of an item",
		Means:    "the prose of an item in Markdown: context, reasons and edge cases",
		Not:      "a field, which a view or a check acts on; a status or a link written again in a body only drifts",
		Commands: []string{"pmo set <id> --body @file.md", "pmo edit <id> --old <text> --new <text>"},
		Stored:   "---\nThe first line of the body.",
	},
	{
		Name: "status", Group: "fields", Fact: Recorded, Source: "the field status, and from while it stands beside the main line",
		Means:    "the stage an item is at: idea, agreed, specced, building, claimed, verified, or beside them on-hold, halted, not-planned and archived",
		Not:      "the phase of a checkpoint, which pmo works out from its work",
		Commands: []string{"pmo set <id> status=building", "pmo board"},
		Stored:   "status: on-hold\nfrom: building",
	},
	{
		Name: "claimed", Group: "fields", Fact: Recorded, Source: "the status claimed",
		Means:    "work said to be done that no run has proved yet",
		Not:      "verified, which needs a proof that names the test, the run or the review that proved it",
		Commands: []string{"pmo set <id> status=claimed", "pmo list --status claimed"},
		Stored:   "status: claimed",
	},
}

var itemFieldTerms = []Term{
	{
		Name: "priority", Group: "fields", Fact: Recorded, Source: "the field priority, P0 to P3",
		Means:    "the order of precedence someone chose: P0 goes first",
		Not:      "urgency, what a delay costs, and benefit, what the work brings; a priority has weighed them already",
		Commands: []string{"pmo set <id> priority=P1", "pmo list --priority P0"},
		Stored:   "priority: P1",
	},
	{
		Name: "class", Group: "fields", Fact: Recorded, Source: "the field class; its kind gives its values",
		Means:    "the sort of an item within its kind: what a feature is worth to its users, who an issue waits for, the part a screen is, how an eval is judged",
		Not:      "priority, the order someone chose: a must-have feature may still wait for a later checkpoint",
		Commands: []string{"pmo set <feature> class=must-have", "pmo matrix"},
		Stored:   "class: must-have",
	},
	{
		Name: "effort", Group: "fields", Fact: Recorded, Source: "the field effort: S, M, L or XL",
		Means:    "how large the work is",
		Not:      "its cost, of which effort is one part",
		Commands: []string{"pmo set <id> effort=M", "pmo matrix"},
		Stored:   "effort: M",
	},
	{
		Name: "rank", Group: "fields", Fact: Recorded, Source: "the field rank, a string that sorts",
		Means:    "the place of an item among the items with the same parent",
		Not:      "priority, which someone chose; a comparison, which orders work by stated criteria",
		Commands: []string{"pmo move <id> --after <id>", "pmo order <id> <id>"},
		Stored:   "rank: c",
	},
	{
		Name: "step", Group: "fields", Fact: Recorded, Source: "the value step of a delivers link",
		Means:    "the place of an item in the work of the checkpoint that delivers it",
		Not:      "rank, its place in the tree",
		Commands: []string{"pmo plan <id> --in <checkpoint> --after <id>"},
		Stored:   "link: delivers <id> step=k (version 2)\nstep: k (on the item, version 1)",
	},
	{
		Name: "tag", Group: "fields", Fact: Recorded, Source: "the field tag, which may repeat",
		Means:    "a free label that groups items across modules and kinds",
		Not:      "a module, which holds its items; a class, whose values the preset fixes",
		Commands: []string{"pmo tag <id> <tag>", "pmo tags", "pmo list --tag <tag>"},
		Stored:   "tag: cli",
	},
	{
		Name: "scope", Group: "fields", Fact: Recorded, Source: "the field scope, a path prefix, which may repeat",
		Means:    "the part of the code an item applies to, so that an agent at work there sees it",
		Not:      "a module, which holds items; a scope only says where a rule or a taskset applies",
		Commands: []string{"pmo add design <title> --scope internal/cli/", "pmo list --for internal/cli/help.go"},
		Stored:   "scope: internal/cli/",
	},
	{
		Name: "path", Group: "fields", Fact: Recorded, Source: "the field path",
		Means:    "where an item is written: the file of a doc or a page, the folder of a module",
		Not:      "a scope, which points into the code and writes nothing",
		Commands: []string{"pmo add doc <title> --path <file>", "pmo set <doc> path=<file>", "pmo docs"},
		Stored:   "path: specs/FORMAT.md",
	},
	{
		Name: "file", Group: "fields", Fact: Recorded, Source: "the field file, which may repeat, with a role, which needs version 2",
		Means:    "a picture or another file of the repository that hangs on an item, maybe as a prototype, as built or as an exploration",
		Not:      "a path, the file pmo writes; pmo never writes a file that hangs on an item",
		Commands: []string{"pmo attach <id> <file> --role prototype", "pmo detach <id> <file>"},
		Stored:   "file: design/screens/roadmap.jpg role=prototype",
	},
	{
		Name: "proof", Group: "fields", Fact: Recorded, Source: "the field proof",
		Means:    "what proved an item: the name of a test, a file, a run or a review",
		Not:      "a claim: an item said to be done is claimed until a proof is named",
		Commands: []string{"pmo set <id> status=verified proof=<test>", "pmo list --uncovered"},
		Stored:   "proof: TestRenameOntoAnIDTheOtherSideAddedKeepsBoth in the text run and in the packed run",
	},
	{
		Name: "target", Group: "fields", Fact: Recorded, Source: "the field target of an eval",
		Means:    "what an eval must come to",
		Not:      "the value, what it came to",
		Commands: []string{"pmo set <eval> target=<target>"},
		Stored:   "target: all 7 checks finish in <= 60 s",
	},
	{
		Name: "value", Group: "fields", Fact: Recorded, Source: "the field value of an eval",
		Means:    "what an eval came to when it was last run",
		Not:      "benefit, what a piece of work brings, for which pmo has no field",
		Commands: []string{"pmo set <eval> value=<value> result=met proof=<run>"},
		Stored:   "value: 35 s",
	},
	{
		Name: "result", Group: "fields", Fact: Recorded, Source: "the field result of an eval, and the value result of a must-pass link",
		Means:    "whether a value passes, met or missed; on a must-pass link, whether that item passed that taskset",
		Not:      "a status, the stage of an item",
		Commands: []string{"pmo set <eval> result=met", "pmo link <id> must-pass <taskset> result=met"},
		Stored:   "result: met\nlink: must-pass repo-seven-checks result=met (a value, in version 2: a store of version 1 takes it after pmo upgrade)",
	},
	{
		Name: "on", Group: "fields", Fact: Recorded, Source: "the field on of a taskset, which may repeat",
		Means:    "a kind that a taskset stands for, so that every item of that kind must pass it without a link",
		Not:      "a must-pass link, which names one item",
		Commands: []string{"pmo add taskset <title> --on checkpoint"},
		Stored:   "on: checkpoint",
	},
	{
		Name: "note", Group: "fields", Fact: Recorded, Source: "the field note of one item",
		Means:    "context left on one item for whoever picks it up next, with no duty in it",
		Not:      "a design, a rule later work must follow; a decision, a choice made with its reason",
		Commands: []string{"pmo set <id> note=<text>", "pmo inbox"},
		Stored:   "note: stopped at the packed run; the text run passes",
	},
}

var derivedTerms = []Term{
	{
		Name: "open", Group: "derived", Fact: Derived, Source: "the status: every status but verified, not-planned and archived",
		Means:    "an item that still has something to be done about it, one on hold included",
		Not:      "work under way: an idea or an item on hold is open, and nobody works on it",
		Commands: []string{"pmo list --open", "pmo tree --open"},
		Stored:   "nothing: pmo reads it from status",
	},
	{
		Name: "blocker", Group: "derived", Fact: Derived, Source: "the blocks links, read on each call",
		Means:    "an item that is not closed and that another item waits for through a blocks link",
		Not:      "a blocks link whose source is closed: the link stays as the reason, and stops nothing",
		Commands: []string{"pmo link <bug> blocks <feature>", "pmo check <id>"},
		Stored:   "nothing of its own: link: blocks <id> on the source, and the status of the source",
	},
	{
		Name: "wait", Group: "derived", Fact: Derived, Source: "the waits-for links, and the order of the checkpoints of a module",
		Means:    "a point on the road that cannot be reached before the points it waits for",
		Not:      "a blocker, which holds up one piece of work through a blocks link",
		Commands: []string{"pmo link <checkpoint> waits-for <checkpoint>", "pmo tree checkpoint --by sequence"},
		Stored:   "link: waits-for <id> on the waiting point; the order of a module is its ranks",
	},
	{
		Name: "ready", Group: "derived", Fact: Derived, Source: "the gates of the item, read by pmo check <id>",
		Means:    "an item that nothing stands between and verified: no open blocker, every must-pass eval and taskset met, its proof named",
		Not:      "next, what can start now; an item may be ready to close while the checkpoint it belongs to still waits, or while a child under it is still open",
		Commands: []string{"pmo check <id>"},
		Stored:   "nothing: pmo reads it from the links, the results and the proof",
	},
	{
		Name: "next", Group: "derived", Fact: Derived, Source: "the order of the work and of the checkpoints, the statuses and the blocks links",
		Means:    "what can be taken up now: in a checkpoint, the first open item of its work that nothing stops; on the road, the first open checkpoint not at work, on hold or halted",
		Not:      "ready, which says an item can close; priority, which someone chose",
		Commands: []string{"pmo tree checkpoint --by sequence", "pmo list --checkpoint <checkpoint>"},
		Stored:   "nothing: pmo reads it from the steps, the ranks, the waits-for links and the statuses",
	},
	{
		Name: "unplanned", Group: "derived", Fact: Derived, Source: "the delivers links of every checkpoint",
		Means:    "work that no checkpoint delivers, directly or through the item it sits under",
		Not:      "on hold, a status someone chose; unplanned is where an item stands, worked out each time; a screen or a group of features, which is no work of its own, and which pmo list --unplanned counts in a note as left out",
		Commands: []string{"pmo list --unplanned --open", "pmo plan <id> --in <checkpoint>"},
		Stored:   "nothing: pmo reads it from the delivers links",
	},
	{
		Name: "subwork", Group: "derived", Fact: Derived, Source: "the parents, and the delivers links of every checkpoint",
		Means:    "an item under another, such as a task under a feature: it belongs to the checkpoint that delivers the item above it, unless a checkpoint delivers it itself",
		Not:      "a gate: open subwork holds back neither the verification of the item above it nor the readiness of either; not unplanned; not counted in the work of the checkpoint, which pmo list --checkpoint gives, with --subwork added after the item each comes through; a screen or a group of features under that work, which is no work of its own, and which a note counts as left out",
		Commands: []string{"pmo list --checkpoint <checkpoint> --subwork", "pmo tree --open", "pmo plan <id> --in <checkpoint>"},
		Stored:   "nothing of its own: the parent of the item, and the delivers links",
	},
	{
		Name: "urgency", Group: "judgement", Fact: Judgement, Source: "no field",
		Means:  "what waiting costs: what is lost for each day the work is not done",
		Not:    "priority, the order someone chose; a P3 bug turns urgent when it holds up a release",
		Stored: "nothing: a priority may record the choice it led to",
	},
	{
		Name: "benefit", Group: "judgement", Fact: Judgement, Source: "no field",
		Means:  "what completing a piece of work brings",
		Not:    "the value of an eval, what a check came to; the class of a feature, what it is worth to its users whenever it comes",
		Stored: "nothing: a priority may record the choice it led to",
	},
}
