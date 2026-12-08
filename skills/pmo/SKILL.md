---
name: pmo
description: pmo is installed on this machine. It keeps a project's goals, features, roadmap, issues, bugs, tasks and docs as items in a file named project.pmo. Use this skill before any work in a repository that has a project.pmo, and whenever the user asks what is open, what is next, where the project stands, or wants a goal, eval, task set, feature, issue, bug, task, checkpoint, milestone, release, decision, design rule or screen recorded, changed or found.
---

# Working in a project that pmo manages

A repository with a `project.pmo` at its root keeps its plan there. Agents do all of the writing, and people and agents both read, so write every title and summary for a person who sees it on the dashboard with no other context.

Without a `project.pmo`, the project is not managed by pmo. `pmo init` starts it, and whether to start it is the user's decision.

**You are the one who runs `pmo`, and the user never does.** The user reads the dashboard and talks to you. So run the command yourself and tell the user what came of it. Never hand the user a `pmo` command, in a reply or in a doc.

## Start

Run these two before any work in the project, and again when your context was cut:

```
pmo summary             where the project stands
pmo tree design --full  every design rule, with its text
```

A design rule holds for all work, so one that you did not read is one you may break. When the rules are too many to take in at once, `pmo tree design` prints the titles alone. Then read the text of each one that touches your work with `pmo show <id>` before you start on it.

## Read

Ask pmo in place of opening files. The store grows with the project, and a command answers in a few lines.

```
pmo tree checkpoint  the roadmap
pmo list             one line for each item, with filters such as --kind issue --status agreed
pmo find <text>      search titles, summaries and bodies
pmo show <id>        one item in full, with its links in both directions
```

`pmo help` lists every command.

## Write

- **Record what you learn when you learn it.** A bug, a gap, an idea or a decision that stays in a conversation is lost with it. Search with `pmo find` first, since the item may exist. Something that is broken is a `bug`: `pmo add bug "<title>" --summary "<what happens>"`. A gap or an open question is an `issue`, and one that needs a word from the user gets `--class discussion`: the dashboard shows those first. A longer text goes into the body, with `--body @<file>` or `--body -` for stdin.
- **Move the status in the commit that earns it.** `claimed` means the work is said to be done. `verified` means a run proved it, and `--proof` or `proof=` says which run. `on-hold` means we chose to wait, and `halted` means something stopped it: link what stopped it with `blocks`.
- **Keep the why, the rules and the looks.** They are three kinds:
  - A `decision` says why: a choice that shapes what the product does, its reason, and what was not chosen. Link it with `shapes`. "No second level of checkpoints" is one, and "do not push yet" is not.
  - A `design` is a rule that all later work must follow.
  - A `screen` is what a person sees in one place: the options that were tried, the verdict on each, and the pictures, which `pmo attach` hangs on it. Link it with `draws` to its feature.
- **Keep the goals measured.** An `objective` says what the project wants, and the `eval` items under it say whether it is reached. After a run, give the eval its `value=`, `result=met` or `result=missed`, and `proof=` in one command. A `taskset` is the work that evals run on, and `serves` links it to them. `pmo link <checkpoint> must-pass <eval>` holds a checkpoint to an eval, and `watches` only shows it there.
- **Put a feature on the road.** `pmo link <checkpoint> delivers <feature>` says when it comes. Work that no user sees and that a delivery needs, such as CI or building an eval, is a `task` that the checkpoint delivers too.
- **Link what belongs together.** `pmo link <id> blocks <id>` and its siblings are what let a person follow the project from one item to the next.
- **Change the store and the generated docs with the `pmo` command only.** A hand edit to `project.pmo` can break the order that makes git merges clean, and a hand edit to a generated doc is lost at the next write.

Run `pmo check` and `pmo render --check` before a commit, act on a reminder that your work caused, and commit `project.pmo` together with the docs it wrote.

## Talk about items

Call an item by its title, and add its ID where the reader may act on it, such as "The store works (`store-works`)". A number such as `1.4` changes when items move, so it never stands alone.
