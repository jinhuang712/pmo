# pmo

A project's context kept as items in one file (`project.pmo`), with every doc generated from it. Contracts: `PROPOSAL.md`, `specs/FORMAT.md`, `CLI.md`.

- Build: `go build -o bin/pmo ./cmd/pmo` (Go 1.27, darwin or linux; needs `git` for the merge driver).
- Test: `go test ./...` (the end-to-end tests build the binary and use real git repositories), then `go vet ./...` and `gofmt -l .`.
- Use: `pmo init` once per clone, then `pmo help`.
