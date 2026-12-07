# The `.pmo` file format, version 1

`project.pmo` is the store of a project: one text file in the repository root, kept in git. It holds every item. pmo loads it into an in-memory SQLite database on each run and writes it back whole after a change. Nothing else is stored, so there is no cache to repair.

The format has two aims, and each rule below serves one of them:

- **One content, one file.** The same set of items always gives the same bytes, whoever writes it and in whatever order the changes were made. A diff then shows only what changed.
- **git can merge it.** Two branches that change different things merge without help, and pmo's own merge handles the rest.

---

## The file

```
pmo 1

== a48w8
kind: feature

title: Push back

summary: the agent says what does not fit and why

status: verified

priority: P1

parent: gp1xf

rank: a2

link: blocks k7f3q

---
The agent names the part of the idea that does not fit.
See [[k7f3q]] for how a rejected point is dropped.

== gp1xf
kind: feature

title: Writing the docs with you

status: building

rank: a0
```

9 rules:

- The file is UTF-8 with LF line ends, and it ends with one newline.
- The first line is `pmo 1`, the format version. A reader refuses a version it does not know.
- An item starts at a line `== <id>` and runs to the next such line or the end of the file.
- A field is a line `<key>: <value>`. A key is lowercase letters and hyphens. A value is one line with no space at either end, and it is never empty.
- One empty line stands between two fields, before `---` and between two items. The empty lines let git merge changes to two neighbouring fields.
- Items are sorted by ID in byte order.
- Fields are written in this order: `kind`, `title`, `summary`, `status`, `priority`, `parent`, `rank`, then every unknown key sorted by key and value, then every `link` sorted by type and target.
- A field with no value is left out.
- A key the reader does not know is kept and written back unchanged, so an older pmo does not destroy what a newer one wrote.

---

## IDs

An ID is 5 characters. The first is a letter and the rest are letters or digits, from the alphabet `0123456789abcdefghjkmnpqrstvwxyz`, which leaves out `i`, `l`, `o` and `u`. A new ID is drawn at random and drawn again when it is already in the file.

An ID never changes. It carries no meaning: not the kind, not the place in the tree and not the order of creation.

The file keeps no record of removed items, so the ID of a removed item can be drawn again by chance: about once in 23 million draws for each removed item.

---

## Fields

| Key | Holds | Required |
|---|---|---|
| `kind` | the kind of item, such as `feature` | yes |
| `title` | the name a reader sees | yes |
| `summary` | what it is in a few words | no |
| `status` | the stage it is at | yes |
| `priority` | `P0` to `P3` | no |
| `parent` | the ID of the item it sits under | no |
| `rank` | its place among the items with the same parent | yes |
| `link` | `<type> <id>`: a relation to another item. The key may repeat | no |

Which kinds, statuses and link types exist is the preset's business and not the format's. The format accepts any value.

**Rank.** A rank is a string of digits and lowercase letters. Siblings are ordered by rank in byte order, and then by ID when two ranks are equal. A new rank is chosen between its two neighbours, so placing an item never changes another item. Two branches can give two items the same rank, and the ID then settles the order the same way for everyone.

---

## The body

The body is Markdown. It starts after the first line `---` of the item. Empty lines at its start and end are dropped. An item with no body has no `---` line.

A body line that starts with `== `, or with backslashes followed by `== `, is written with one more backslash in front, and a reader takes that backslash off. No body line can then be read as the start of an item.

**References.** `[[<id>]]` in a body points at another item. It is stored with the full ID. A doc shows it as the item's number, title and link.

---

## Problems a file may hold

A file that follows the rules above always loads. After a merge it may still hold 4 kinds of problem, which `pmo check` lists:

- a `parent` that names no item, which is shown at the root
- a `link` or a reference that names no item
- an item whose parents form a loop
- a body that holds merge markers

---

## Merging

pmo merges two versions of the file against their common ancestor, item by item and field by field.

| Case | Result |
|---|---|
| an item is new on one side | kept |
| an item is new on both sides with the same ID and different content | conflict |
| an item is removed on one side and unchanged on the other | removed |
| an item is removed on one side and changed on the other | kept as changed, and reported as a conflict |
| a field is changed on one side | the changed value |
| a field is changed to the same value on both sides | that value |
| a field is changed to different values | ours, and reported as a conflict |
| a field is removed on one side | counts as a change to no value, and follows the three rows above |
| an unknown key is changed | all its values count as one field, and follow the same rows |
| a `link` is added or removed on either side | each addition and removal is applied |
| the body is changed on both sides | merged line by line, with merge markers and a conflict where both changed the same lines |

The result is written in the format above. When there is a conflict, pmo names the item, the field and both values on stderr and ends with exit code 1, so git marks the file as unmerged.
