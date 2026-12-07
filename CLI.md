# CLI

The contract of the `pmo` command: what a person or a program may call, and what comes back. The commands are the only way to read or change the store. The tables behind them are not part of the contract.

Status: ✅ built · ⬜ planned.

---

## Global rules

- pmo looks for `project.pmo` in the current directory and then in each directory above it. `-C <dir>` starts the search in `<dir>`.
- An ID is an item's name, such as `push-back`: a short phrase in lowercase that people read and say. `specs/FORMAT.md` gives its rules.
- Where a command takes an `<id>`, it takes the full ID, a former ID of the item, or any start of the ID that fits one item only. An ID that fits none or several is a failure, and stderr lists up to 3 items that are close.
- stdout holds the result and nothing else. stderr holds errors and conflict reports.
- `--json` prints the result as one JSON value. Without it, the output is plain text made to be short.
- A command that changes the store takes a lock on it, reads it, changes it and writes it back whole in one step. Two commands at once never lose each other's change.
- A command that changes the store writes the docs again in the same step, as `pmo render` does. The docs in the working tree then always match the store, and nobody has to remember to render. Only git can make them differ, by a merge or a checkout.
- A change that the preset rules out is refused, and stderr says which rule.

## Exit codes

| Code | Means |
|---|---|
| `0` | done |
| `1` | failed: an item not found, a value the preset rules out, a merge conflict, no store |
| `2` | called wrongly: an unknown command or flag, a missing argument |
| `4` | `check` found a problem, or `render --check` found a doc out of date |

---

## Commands

### ✅ `pmo init`

Called by a person, once per clone. Creates `project.pmo` when there is none. In a git repository it also does 3 things, so that git merges the store and the docs with pmo:

- writes `*.pmo merge=pmo` to `.gitattributes`, and the block that names every doc, as `render` does
- sets `merge.pmo.driver` and `merge.pmo-doc.driver` in the repository's git config
- adds the lock file to `.gitignore`

A driver calls `pmo` by name when the `pmo` on the `PATH` is the program that runs `init`, and by its full path otherwise. Running `init` again changes nothing that is already right, and repairs a driver whose path no longer exists.

Prints one line for each thing it did.

### ✅ `pmo add <kind> <title>`

Called by an agent or a person. Creates an item with the first status of the preset.

| Flag | Does |
|---|---|
| `--id <id>` | gives it that ID. Without it, the ID is made from the title: lowercase words joined by hyphens, cut at a word to at most 40 characters |
| `--in <id>` | puts it under that item. Without it, the item sits at the root |
| `--before <id>` · `--after <id>` | puts it next to that sibling. Without either, it goes last |
| `--status <s>` · `--priority <p>` · `--summary <text>` | set the field |
| `--body -` · `--body @<file>` | read the body from stdin or from a file |

It fails when the ID is taken or when no ID can be made from the title, such as a title with no Latin letters. stderr then says to pass `--id`, and names the item that holds the ID.

Prints `<id>  <status>  <title>`.

### ✅ `pmo set <id> <field>=<value>...`

Changes one or more of `title`, `summary`, `status`, `priority` and `kind`. An empty value removes a field that is not required. `--body -` or `--body @<file>` replaces the body. A reference in the body is checked and stored with its full ID.

Prints `<id>  <status>  <title>`.

### ⬜ `pmo edit <id> --old <text> --new <text>`

Changes part of a body: it replaces the one place where `<text>` of `--old` stands with the text of `--new`. It fails when the old text is not in the body or is there more than once, so a change never lands in the wrong place. A caller sends only the part that changes, and not the whole body. `--old -` or `--new -` reads that text from stdin.

Prints `<id>  <title>`.

### ⬜ `pmo import <file>`

Called once for each doc that was written by hand. Reads a Markdown file and makes a `doc` item from it, with one `section` item for each heading, nested as the headings are. The first heading of level 1 is the title of the doc, and the text before the first section is its body. A heading inside a code block is text. The doc's `path` is the file, so the next write replaces the file with the generated one.

| Flag | Does |
|---|---|
| `--id <id>` | gives the doc that ID. Without it, the ID is made from the file name, such as `proposal` from `PROPOSAL.md` |
| `--in <id>` | puts the doc under that module |

A section's ID is the doc's ID, a hyphen and the ID made from its title, cut to 40 characters. When two sections of one doc would get the same ID, the later ones get `-2`, `-3` and so on, since an import cannot ask. It fails when the file is already a generated doc, or when the doc's ID is taken.

Prints `<id>  <n> sections  <path>`.

### ✅ `pmo rename <id> <new-id>`

Gives an item a new ID, for a name that no longer fits. In the same step it rewrites every `parent`, `link` and reference that points at the item, and keeps the old ID on the item as a former ID, so the old name still finds it. `--forget` keeps no former ID, which suits an item that no other clone has seen, such as one renamed to settle two items that were given the same ID. It fails when the new ID is taken or breaks the rules for an ID.

Prints `<old-id> -> <new-id>  <title>`.

### ✅ `pmo move <id>`

Changes where an item sits and changes no other item.

| Flag | Does |
|---|---|
| `--in <id>` · `--root` | gives it a new parent, or none |
| `--before <id>` · `--after <id>` · `--first` · `--last` | places it among its siblings |

An item cannot move under itself or under one of its own descendants. Prints `<id>  <number>  <title>` with the item's new number.

### ✅ `pmo link <id> <type> <id>` · `pmo unlink <id> <type> <id>`

Adds or removes a relation. Adding one that exists, or removing one that does not, changes nothing and is not a failure.

Prints `<id> <type> <id>`.

### ✅ `pmo rm <id>`

Removes an item. It is refused while the item has children, or while another item links to it or refers to it in a body; stderr lists them. `--force` removes it anyway and leaves the links and references for `check` to report.

Prints `removed <id>  <title>`.

### ✅ `pmo show <id>`

Prints the item in full: its ID, its former IDs, number, kind, title, summary, status and priority, its parent and children, its links in both directions with the title of the other item, the items that refer to it, and its body.

### ✅ `pmo list`

Prints one line for each item, `<id>  <number>  <status>  <priority>  <kind>  <title>`, in tree order.

| Flag | Keeps |
|---|---|
| `--kind <k>` · `--status <s>` · `--priority <p>` | items with that value. A flag may repeat, and a comma separates several values |
| `--in <id>` | that item's descendants |

### ✅ `pmo tree [<kind>]`

Prints the items as an outline, each line with the status mark, the number, the title, the summary and the ID. With a kind, only that kind's tree. `--in <id>` prints one branch.

### ✅ `pmo render`

Writes every doc of the project: the docs the preset makes from the items of a kind, and one file for each `doc` item. *Docs* below says where each one goes. Each doc starts with a comment that says it is generated and must not be edited. A reference in a body becomes the item's number, title and link. Prints one line for each file it wrote or left unchanged.

`--check` writes nothing, prints each doc that is out of date and exits with `4` when there is one.

`render` also keeps a block in `.gitattributes` that names every doc it writes with `merge=pmo-doc`, so git merges each of them with pmo. `render --check` reports that block when it is out of date.

A person runs `render` after a git merge or rebase, and commits the result. `render --check` belongs in CI, where it catches a doc that was edited by hand or left behind by a merge.

### ✅ `pmo check`

Lists the problems the store holds, one per line, and exits with `4` when there is one. The problems are the 4 kinds in `specs/FORMAT.md`, and every item that breaks a rule of the preset.

### ✅ `pmo merge-file <base> <ours> <theirs>`

Called by git, never by a person. Merges the three files as `specs/FORMAT.md` says and writes the result to `<ours>`. Exits with `1` on a conflict.

### ✅ `pmo merge-doc <base> <ours> <theirs> <path>`

Called by git, never by a person. Merges a generated doc line by line and writes the result to `<ours>`. Where both sides changed the same lines it keeps ours and says on stderr that `<path>` is out of date and that `pmo render` writes it again. It always exits with `0`: a doc can be written again from the store, so it is never a conflict a person has to settle.

### ✅ `pmo version`

Prints the version of pmo and the format version it writes.

---

## The preset

One preset is built in. It is data in one place of the code, and no command reads a kind, a status or a link type from anywhere else.

| Kind | May sit under | Has | Written as |
|---|---|---|---|
| `module` | nothing | a `path` | a folder for the docs of its items |
| `doc` | a `module`, or nothing | a `path` | the file at its `path` |
| `section` | a `doc` or a `section`, to 5 levels | | a heading in its doc |
| `feature` | a `feature`, to 3 levels, or a `module` | a status | `FEATURES.md` |
| `checkpoint` | a `checkpoint`, to 2 levels, or a `module` | a status | `ROADMAP.md` |
| `issue` · `bug` | a `module`, or nothing | a status | `ISSUES.md` |
| `task` | any item but a `module`, a `doc` or a `section` | a status | none yet |

A kind with no status takes none, and a kind with a `path` needs one. `set` takes `path=<value>` for those kinds.

### Docs

- **A module is a unit of management**: a part of the project with its own features, roadmap and issues. An item belongs to the module it sits under, directly or through its parents, and to none when it sits under none. `pmo move <id> --in <module>` moves it to another one. A link or a reference may point at any item of any module.
- **Each module has its own docs.** `FEATURES.md`, `ROADMAP.md` and `ISSUES.md` of a module are written into the folder at its `path`. Those of the items under no module are written next to the store. Numbers start again in each module.
- **A doc with no item is not written.** The command that removes the last item of a doc, or that changes a `path`, also removes the file it leaves behind.
- **`ISSUES.md` has one part for issues and one for bugs**, each numbered on its own and ordered by rank.
- **A `doc` item is a doc someone wrote**: its title is the heading of level 1, its body is the text under it, and each `section` under it is a heading with its own body, one level deeper for each level of nesting. A section shows no ID line and no status. It carries an anchor with its ID, so a reference can point at it.
- **A reference becomes a link** from the doc it is written in to the doc that holds the target, as a relative path: `[[push-back]]` in `docs/app/PROPOSAL.md` becomes `[1.4 Push back](FEATURES.md#push-back)` when that feature is in the same module, and `[1.4 Push back](../../FEATURES.md#push-back)` when it is under none. A reference to a section shows the section's title, and one to a doc shows the doc's title.
- **Two docs never share a file.** A `path` that another item holds, or that a doc of the preset would use, is refused.

| Status | Mark | Means |
|---|---|---|
| `idea` | 💭 | raised and not yet agreed |
| `agreed` | ⬜ | we will do it |
| `specced` | 📐 | how it works is written down |
| `building` | 🟨 | work has started |
| `claimed` | ❔ | said to be done and not yet proven |
| `verified` | ✅ | proven |
| `not-planned` | 🚫 | we will not do it |

Any status may follow any other. Priorities are `P0` to `P3`.

| Link type | From | To | Read backwards as |
|---|---|---|---|
| `delivers` | `checkpoint` | any item but a `module`, a `doc` or a `section` | `delivered-by` |
| `blocks` | any item | any item | `blocked-by` |
| `relates` | any item | any item | `relates` |

A number is an item's place in its tree, such as `1.4`. Each part counts the item among the siblings of its own kind, so the first feature and the first checkpoint are both `1`. It is shown and never taken as input, since it changes when items move.
