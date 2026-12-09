---
name: pmo
description: pmo keeps a project's goals, features, roadmap, issues, bugs, tasks and docs as items in a file named project.pmo. Use this skill before any work in a repository that has a project.pmo, and whenever the user asks what is open, what is next, where the project stands, or wants a goal, eval, task set, feature, issue, bug, task, checkpoint, milestone, release, decision, design rule or screen recorded, changed or found.
---

# Working in a project that pmo manages

A repository with a `project.pmo` at its root keeps its plan there. Agents do all of the writing, and people and agents both read, so write every title and summary for a person who sees it on the dashboard with no other context.

Without a `project.pmo`, the project is not managed by pmo, and nothing here applies to it.

When the project has a `project.pmo` and the shell does not find `pmo`, the program is missing on this machine. Ask the user whether you may install it, and then run:

```
curl -fsSL https://raw.githubusercontent.com/jinhuang712/pmo/main/install.sh | sh
```

It puts one program in `~/.local/bin`, checked against the checksums of its release, and installs nothing else. `pmo init`, once in each clone, then lets git merge the store with pmo.

The `pmo` command is made for agents, and the dashboard for people. This skill says what pmo holds and how to keep it true. How you work, and how you talk with the user, is between the two of you.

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

`pmo help` lists every command, and `pmo help <command>` the flags of one.

## Write

- **Record what you learn when you learn it.** A bug, a gap, an idea or a decision that stays in a conversation is lost with it. Search with `pmo find` first, since the item may exist. Something that is broken is a `bug`: `pmo add bug "<title>" --summary "<what happens>"`. A gap or an idea is an `issue`, and a question that only the user can settle is an `issue` with `--class discussion`: one question to an item, with its options in the body, and `pmo link <question> blocks <work>` for what stands still until it is answered. The answer closes it, as its `proof`. A longer text goes into the body, with `--body @<file>` or `--body -` for stdin.
- **Move the status in the commit that earns it.** `claimed` means the work is said to be done. `verified` means a run proved it, and `--proof` or `proof=` says which run. `on-hold` means we chose to wait, and `halted` means something stopped it: link what stopped it with `blocks`.
- **Keep the why, the rules and the looks.** They are three kinds:
  - A `decision` says why: a choice that shapes what the product does, its reason, and what was not chosen. Link it with `shapes`. "No second level of checkpoints" is one, and "do not push yet" is not.
  - A `design` is a rule that all later work must follow.
  - A `screen` is what a person sees in one place: the options that were tried, the verdict on each, and the pictures, which `pmo attach` hangs on it. Link it with `draws` to its feature.
- **Keep the goals measured.** An `objective` says what the project wants, and the `eval` items under it say whether it is reached. After a run, give the eval its `value=`, `result=met` or `result=missed`, and `proof=` in one command. A `taskset` is the work that evals run on, and `serves` links it to them. `pmo link <checkpoint> must-pass <eval>` holds a checkpoint to an eval, and `watches` only shows it there.
- **Put a feature on the road.** `pmo plan <feature> --in <checkpoint>` says when it comes, and takes it out of the checkpoint it was in. `--first`, `--before <id>` and `--after <id>` put the work of a checkpoint in order, and `pmo list --checkpoint <id> --open` prints what is left of it. Work that no user sees and that a delivery needs, such as CI or building an eval, is a `task` that the checkpoint delivers too.
- **Link what belongs together.** `pmo link <id> blocks <id>` and its siblings are what let a person follow the project from one item to the next.
- **Change the store and the generated docs with the `pmo` command only.** A hand edit to `project.pmo` can break the order that makes git merges clean, and a hand edit to a generated doc is lost at the next write.

Run `pmo check` and `pmo render --check` before a commit, act on a reminder that your work caused, and commit `project.pmo` together with the docs it wrote.

## Names

The title of an item is what a person knows it by, and its ID, such as `store-works`, is what a command takes. A number such as `1.4` changes when items move, so it names nothing for long.
