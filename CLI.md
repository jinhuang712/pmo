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

- writes `*.pmo merge=pmo` and, for each doc of the preset, `<doc> merge=pmo-doc` to `.gitattributes`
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

Writes the docs of the preset next to the store. Each doc starts with a comment that says it is generated and must not be edited. A reference in a body becomes the item's number, title and link. Prints one line for each file it wrote or left unchanged.

`--check` writes nothing, prints each doc that is out of date and exits with `4` when there is one.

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

## The preset of version 1

One preset is built in. It is data in one place of the code, and no command reads a kind, a status or a link type from anywhere else.

| Kind | May sit under | Doc |
|---|---|---|
| `feature` | `feature`, to 3 levels | `FEATURES.md` |
| `checkpoint` | `checkpoint`, to 2 levels | `ROADMAP.md` |
| `issue` · `bug` | nothing | none yet |
| `task` | any item | none yet |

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
| `delivers` | `checkpoint` | any item | `delivered-by` |
| `blocks` | any item | any item | `blocked-by` |
| `relates` | any item | any item | `relates` |

A number is an item's place in its tree, such as `1.4`. Each part counts the item among the siblings of its own kind, so the first feature and the first checkpoint are both `1`. It is shown and never taken as input, since it changes when items move.
