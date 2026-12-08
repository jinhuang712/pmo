---
name: pmo
description: pmo is installed on this machine. It keeps a project's features, roadmap, issues, bugs, tasks and docs as items in a file named project.pmo. Use this skill before any work in a repository that has a project.pmo, and whenever the user asks what is open, what is next, where the project stands, or wants a feature, issue, bug, task, checkpoint or decision recorded, changed or found.
---

# Working in a project that pmo manages

A repository with a `project.pmo` at its root keeps its plan there. An agent does most of the writing, and people and agents both read, so write every title and summary for a person who sees it on the dashboard with no other context.

Without a `project.pmo`, the project is not managed by pmo. `pmo init` starts it, and whether to start it is the user's decision.

## Read

Ask pmo in place of opening files. The store grows with the project, and a command answers in a few lines.

```
pmo summary          where the project stands
pmo tree checkpoint  the roadmap
pmo list             one line for each item, with filters such as --kind issue --status agreed
pmo find <text>      search titles, summaries and bodies
pmo show <id>        one item in full, with its links in both directions
```

`pmo help` lists every command.

## Write

- **Record what you learn when you learn it.** A bug, a gap, an idea or a decision that stays in a conversation is lost with it. Search with `pmo find` first, since the item may exist.
- **Move the status in the commit that earns it.** `claimed` means the work is said to be done. `verified` means a run proved it, and the body says which run.
- **Link what belongs together.** `pmo link <id> blocks <id>` and its siblings are what let a person follow the project from one item to the next.
- **Change the store and the generated docs with the `pmo` command only.** A hand edit to `project.pmo` can break the order that makes git merges clean, and a hand edit to a generated doc is lost at the next write.

Run `pmo check` and `pmo render --check` before a commit, and commit `project.pmo` together with the docs it wrote.

## Talk about items

Call an item by its title, and add its ID where the reader may act on it, such as "The store works (`store-works`)". A number such as `1.4` changes when items move, so it never stands alone.
