# Working on pmo

pmo keeps a project's context as items in `project.pmo` and writes the docs from it. This repository is managed by pmo itself, so the rules below are also how a user of pmo is meant to work. When a rule is awkward to follow, that is a finding about pmo: record it as an item.

## Where things are

| What | Where | Changed by |
|---|---|---|
| Why pmo exists, what we want and do not want | `PROPOSAL.md` | hand |
| The store's file format and the merge rules | `specs/FORMAT.md` | hand |
| Every command and what it prints | `CLI.md` | hand |
| Features, the roadmap, issues, bugs, tasks | `project.pmo` | the `pmo` command only |
| `FEATURES.md`, `ROADMAP.md` | generated from the store | never by hand |

## Rules

- **Ask pmo, and do not read the store.** `pmo tree`, `pmo list` and `pmo show <id>` answer in a few lines. `project.pmo` grows with the project, and reading it costs what the old docs cost. Start with `pmo help`.
- **Change items with the `pmo` command only.** An edit to `project.pmo` by hand can break the order that makes merges clean, and an edit to a generated doc is lost at the next write.
- **Name an item by its ID and its title together**, such as "`wz0s4` The store works". An ID alone tells a reader nothing, and a number such as `1.4` changes when items move.
- **Move an item's status in the commit that earns it.** `claimed` means the work is said to be done, and `verified` means a run proved it. The body of a verified item says what proved it.
- **Record a finding when it is found.** A bug, a gap or an idea becomes an item with `pmo add` at once, since a finding kept in a conversation is lost with it.
- **Change a contract in the same commit as the code.** `CLI.md` and `specs/FORMAT.md` are what users and other tools rely on, so the program must never be ahead of them.
- **After a merge or a rebase, run `pmo render` and commit the result.** git can leave a doc one step behind the store, and `pmo render --check` says whether it did.

## Build and check

```
go build -o bin/pmo ./cmd/pmo
go test ./...
go vet ./...
gofmt -l .
pmo check
pmo render --check
```

All six must pass before work lands. `go install ./cmd/pmo` puts the program on the `PATH`, and `pmo init` once per clone lets git merge the store with pmo.
