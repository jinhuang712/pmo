---
name: pmo
description: pmo keeps a project's goals, features, roadmap, issues, bugs, tasks and docs as items in project.pmo. Use before any work in a repo with project.pmo, and whenever asked what is open, what is next, where the project stands, or to record or inspect any item.
---

# Working in a pmo-managed repository

If `project.pmo` exists at the repository root, the plan lives there. A title reads best as one short sentence with few punctuation marks, but the project's own title style comes first. Without `project.pmo`, nothing here applies.

If `pmo` is not installed yet, ask the user before running:

```sh
curl -fsSL https://raw.githubusercontent.com/jinhuang712/pmo/main/install.sh | sh
```

Then run `pmo init` once per clone so git merges `project.pmo` cleanly.

## Start

Run these before working (and after context compaction):

```sh
pmo summary                     # current state, unplanned count, attention queue, and store lag
pmo tree design --titles        # list design/coding/doc rules; filter with --tag or --for <path>
pmo show <id>                   # read relevant rule bodies in full before editing
```

To move a project's existing docs into pmo, `pmo docs --unmanaged` lists the Markdown files that pmo does not manage yet. Bring each doc in with `pmo import <file>`. Say once, with `pmo docs --leave <pattern>`, which files stay outside: agent files, the skills a repository ships, test fixtures.

## Capture & Attention

- **Log side findings immediately**: whenever you spot a bug, edge case, or follow-up debt, capture it in one line without touching code or markdown files: `pmo add issue "<title>"` (or `pmo add bug "<title>" --summary "..."`). Schedule later with `pmo plan <id> --in <checkpoint>`.
- **What waits for a person blocks the work**: a choice, a look at the result, a run on a machine you cannot reach. Record each such wait once and link it to every item that it holds up: `pmo add issue "<what they must do>" --class discussion --id <new> && pmo link <new> blocks <id>`. `pmo summary` then names it with the work behind it, and `next` goes to work that can go on. A wait told only in a note holds nothing up, and no summary shows it. Once the person has done it, verify that issue with what they said or ran as its `proof`.
- **Check attention**: use `note=` (`pmo set <id> note="..."`) as a model-to-model scratchpad across compactions — `pmo summary` counts halts, missed evals and notes, and its attention line names the lists that hold them; run that line, and digest them into plain-language conversation (humans handle work in dialogue with you, never in the dashboard).

## Read, Write & Verify

- Read with `pmo list` (the unplanned: `pmo list --open --schedulable true --owner :none`; verified items with direct gaps: `pmo list --status verified --direct-gaps :any`), `pmo tree [<kind>]`, `pmo find <text>` (`--whole` for all hits), `pmo show <id>` (`--bone` for a compact skeleton, then `--select <part> --whole`), and `pmo help`. Long text reads cut at 8 KB with `--page <n>` / `--whole`. `pmo list --missing priority,class,tags,proof` lists the items that lack a field, so no script over `--json` is needed. `pmo summary` shows a few items of each group, and `--whole` prints them all.
- `pmo add` derives IDs automatically for both Latin and non-Latin titles (pass `--id <id>` when a title starts with a digit/symbol, is under 2 characters, or needs a custom slug).
- Move status in the commit that earns it: `claimed` -> `verified --proof "<test/run>"`; record `eval` results (`value=`, `result=`, `proof=`) in one command, and run applicable explicit or standing `taskset` gates (`pmo link <target> must-pass <taskset> result=met`) before closing work or checkpoints.
- A checkpoint's deliveries live in its `delivers` links (`pmo plan <id> --in <checkpoint>`), never in its text, which says why and how it is judged: a list in the text drifts from the links. Read its work with `pmo list --from <id> --follow delivers --depth 1`, with the work under it with `pmo list --from <id> --follow owns --depth 1 --select owner_via`, and the open checkpoints of every module in the order of their waits with `pmo list checkpoint --open --by road_depth --select module`.
- Keep `why`, `rules`, and `looks` in `decision`, `design`, and `screen` items (log rejected trade-offs when adding rules or changing contracts); mutate the store and generated docs only through `pmo` (`pmo check` and `pmo render --check` before commit).
- **Speak human**: talk to the user in plain language and item titles only — never expose internal IDs, transient tree numbers, CLI commands, or the filename `project.pmo` (just say "pmo", e.g. "add this to pmo?"). Use IDs only inside your own commands.
- **Unsure? Ask `--help`**: at any command, flag or word you are unsure of, run `pmo <command> --help` (also mid-line, as `pmo plan <id> --in --help`) or `pmo <word> --help` for a kind, a status, a link type or a field, before you guess. Help says what the arguments are, what the command prints, examples that run as written, and what to read next.
- **Version drift**: when a flag or command is unknown, run `pmo version` and `pmo <command> --help` instead of retrying; pmo may be older than this skill, so suggest updating pmo and running `pmo skills install`.
- Follow actionable `pmo: hint:` cues and the `pmo summary` `pmo: note:` on `stderr` mid-session; nothing turns them off. Read with `--no-ids` when you gather what to tell the user: it prints titles and no IDs, and `summary` omits the plain-language note.
