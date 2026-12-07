# pmo — Proposal

> A project's context kept as data, with every doc generated from it.

---

## In short

You rename one feature. Its title sits in a file name, in the feature tree, in the roadmap and in every link that points at it. You or your agent spend the next ten minutes finding them all, and one is still missed.

pmo keeps each fact once, in a small local database, and writes the docs from it.

---

## Why it should exist

A project's context is why it exists, what it does, what comes next and what is broken. Today it is written in Markdown, because people and agents can both read Markdown.

But the Markdown does two jobs: it is the store and it is the view. It is a good view and a poor store. A store needs identity, relations, constraints and queries, and a text file has none of them. Someone has to supply them by hand on every change, and the work grows with the project.

---

### Pain points

---

#### A rename touches everything

In one project of 76 Markdown files, the docs mention 37 item IDs 219 times and link to each other 191 times. An item's title is part of its file name and of every link to it. Its ID follows its place in the tree, so a reorder renumbers it and every mention of it.

That project's own rule says what this costs: "A rename fixes every link and mention in the same change."

---

#### A question means reading a file

"Which bugs are open?" has no answer short of reading the whole issue list. An agent pays for that reading in tokens, in every session, and the price follows the size of the docs. One monorepo holds 526 Markdown files and 7.3 MB of them.

---

#### One fact lives in several places

That monorepo has three product lines, each with its own roadmap. Its root roadmap is a table kept by hand: each line's current state, its open issues and its open discussions. Every cell could be counted from the other docs, and every cell goes stale when they change.

In the same repo, the feature index was changed 371 times in three months and the roadmap 320 times. Many of those changes copy a status from one doc to the other.

---

#### An idea moves house as it grows

An idea starts as a line in the to-do list. When it is agreed, it is cut from there and pasted into the feature list. When it is scheduled, it is written into the roadmap as well. It is one thing the whole time, and it is rewritten at each step.

---

#### A doc has one order

A feature list is ordered as a tree. To see the same items by stage, by priority or by product line, someone has to write another doc, and then keep it true.

---

## Why now

Agents now write most of these docs. To an agent, a command is as easy as an edit, so the old reason to keep everything in prose, that people will not fill in forms, is gone.

A model also reads prose well. So only what is filtered, sorted or counted needs to be a field, and everything else can stay a sentence. A tracker no longer has to grow a field for every question.

---

## The idea

Keep the project's context as items in a database, and treat every doc as a view of it.

An item has an ID that never changes. Other items point at the ID. The title, the number, the file name and the link are worked out when a doc is written, so they are always right.

---

## What we want

7 wants:

- **Change a thing in one place**: a rename, a reorder or a move is one command, and nothing else has to be found and fixed.
- **Ask and not read**: what is open, what a checkpoint delivers and what points at an item each come back from one call.
- **One item from idea to proof**: an item keeps its identity while it moves through its stages, and no doc has to hand it to another.
- **Docs that are still there**: the repo keeps readable Markdown, so a reader needs no tool.
- **Work that travels with git**: the store is text that git can merge, and anyone who clones the repo and installs pmo gets the same database.
- **Several views of the same items**: a tree, a board by stage and a summary by product line come from the same data.
- **A method that works on day one and can be swapped**: pmo ships with one set of item kinds, docs and stages, and that set is data on top of the engine and not part of it.

---

## What we don't want

5 things the project refuses to become:

- **A server or an account**: a local tool has nothing to host, pay for or log in to, and the repo is already the place a team shares.
- **A form to fill in**: every field that no view uses is a cost on every item, which is how a tracker grows until people avoid it.
- **Generated docs that are edited by hand**: two places to change a fact are two sources of truth, and they drift apart.
- **A database that callers query raw**: once scripts read the tables, the tables can never change, so the commands are the contract.
- **A tool that needs looking after**: a daemon, a sync service or a cache that can break takes back the time the tool saved.

---

## Who it is for

3 kinds of user:

- **A person who runs a project with agents**: they get one place to ask where the project stands, and docs that stay true without a clean-up pass.
- **An agent that works in the project**: it gets short commands in place of long files, IDs that still point at the right item next week, and a refusal when it writes something the project's method rules out.
- **A contributor to an open-source project that uses pmo**: they read the generated docs with no tool, and install pmo only to change them.

---

## Risks

5 risks:

- **A merge sometimes needs a person**: two people can change the same field of the same item. pmo merges item by item and field by field, so only that case is left.
- **A contributor edits a generated doc**: the change is lost at the next render. A check in CI compares the docs with the store and fails the change.
- **The store's format outlives every version**: a mistake in it is paid for in every repo that uses it. The format carries a version, and the first release covers few item kinds so the format is used before it grows.
- **The scope runs away**: item kinds, views and a web page are each easy to add. The first release covers features and the roadmap on one real project.
- **The project half moves**: while some docs are generated and others are still written by hand, the hand-written ones link to items the old way. The remaining docs move in as the store proves itself.
