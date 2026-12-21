# Brief: what three days of 0.2.1 in use showed, and the plan

Written on 2026-12-21 by the agent that ran the review, for the session that takes the work up. That session has not seen the review, so everything it needs is here or in pmo.

The owner agreed to the order of the five steps on 2026-12-21. Two choices are still the owner's, in steps 1 and 3.

## Start here

- **The work is in pmo.** The checkpoint "What two projects that use pmo ran into on 0.2.1 is fixed" delivers it, in the order of the steps below. Each item holds its own evidence and how it is judged. This brief holds what the items share: the order, the reasons, and how the counts are made.
- **Read `AGENTS.md` and every design rule before the first change.** Six rules bind this work most:

  | Rule | What it means here |
  |---|---|
  | pmo reminds and never polices how people work | step 4 adds a reminder and no gate |
  | A question is answered by composing general queries, never by a read of its own | the skeleton is a piece that every read shares |
  | A command does one whole thing and prints little | a step that prints more has to earn it |
  | pmo guides agents with one-line hints, not with skills or hooks | step 3 changes how often a hint shows, and adds no hook |
  | Report the facts and guess no cutoffs | a step is judged by a count against its count today, and by no target |
  | Derive answers from shared project facts | a count that two commands give comes from one place |

- **One step, one worktree, landed before the next.** Each step stands alone.
- **A change to what a command prints changes `CLI.md` in the same commit.**
- **Each command that a step changes is run by hand on a real store** before the checkpoint closes, as the taskset "Each change is run by hand on a real store before its checkpoint closes" says.
- **Ask the owner at steps 1 and 3**, with the options of this brief side by side. Steps 0, 2 and 4 need no answer.

## Where it comes from

| Source | Size |
|---|---|
| Codex sessions of two projects that use pmo, 2026-12-19 02:42 to 2026-12-21 15:12 | 2793 calls of pmo in 1043 shell calls, 24 of 181 sessions |
| A run by hand on a new store | about 40 commands: plan, close, edit, batch, merge |
| Reads on the larger of the two stores, and on pmo's own | 1215 and 970 items |

## The verdict

pmo is a good ledger. It is fast, hard to break, and it merges.

| What | Seen |
|---|---|
| Speed | the summary of 1215 items takes 0.45 s |
| Failures | 19 of 1043 shell calls |
| Merge | each branch changed two items and added one; all merged by field, and the one field both changed was named |
| Store | the check and the docs are clean in both projects after 82 commits to the store |
| Page | 2.45 MB for 1215 items, loaded in 62 ms, no error |
| Plain replies | 0 of 338 replies to a person show an item ID or a pmo command |

The cost lies in reading and in guessing words. The work below follows that order.

## The plan

```
0 keep the counts ──▶ 1 read less ──▶ 2 guess less ──▶ 3 hints that are read ──▶ 4 the check names the gaps
```

| Step | Size | Waits for the owner | Where in the code |
|---|---|---|---|
| 0 Keep the counts | small | no | `scripts/`, `design/field-use-after-0-2-1/reference/` |
| 1 Read less | medium | yes: the shape of the skeleton | `internal/cli/show.go`, `cut.go`, `select.go` |
| 2 Guess less | small | no | `internal/cli/call.go`, `cut.go`, `internal/engine/plan.go` |
| 3 Hints that are read | small | yes: how often the cue shows | `internal/cli/hints.go` |
| 4 The check names the gaps | small | no | `internal/views/reminders.go` |

### 0. Keep the counts

**Why.** This is the fourth review of pmo in use. Each time its counts came from scripts that were written for it and not kept. Every step below is judged by the same counts.

**What.** One kept tool reads the sessions of an agent and prints the tables of this brief. One taskset says when a review is run and what is read beside the counts.

- The original prototype (`reference/counts.py`, removed once replaced) gave the baseline numbers below. The kept Go tool is `scripts/fieldcounts` (`go run ./scripts/fieldcounts ...`), and "How the counts are made" says how to run it.
- The tools of this repository are Go programs under `scripts/`, as `scripts/releaseguard` is, and `scripts/fieldcounts` follows the same layout.
- It reads Codex sessions alone. The earlier reviews also read Claude Code and Antigravity, by hand.
- A session of an agent holds what a person wrote and what a project holds. A test of the tool uses sessions made for it, and names no project.

**Judged by.** On the same sessions and the same window, the kept tool gives the numbers of the reference.

### 1. Read less

**Why.** More than half of the reads of one item were cut by the agent that asked for them.

| How one item was read | Calls | Of 896 |
|---|---|---|
| Cut with `head`, `tail`, `sed`, `cut` or `awk` | 469 | 52% |
| As printed | 282 | 31% |
| Sliced by a script | 77 | 9% |
| Searched with `grep` or `rg` | 68 | 8% |

- 420 of the 896 asked for the body by name, and 247 of those were then cut.
- The body is 23% to 41% of what is printed for the five items read most. The rest is links, context, files and proof.
- One session read one item 43 times. Why was not looked into, and it is the first thing to find out: a reader that looks again after each of its own changes needs what changed, and a skeleton does not give that.
- Bodies are seldom long: 4 of 773 work items of the larger store pass 8 KB, and 2 of those 4 have no heading. An outline of headings would be empty for them.
- `proof` and the body grow as logs with dated entries, and a reader wants the newest.

**What.** The owner's idea of 2026-12-21, a skeleton. The first read of an item prints each part as its size and its first line. A part is then read whole by its name. It is a general piece that every read shares, and no read of its own.

The owner's choice, before it is built:

| | A. Skeleton by default past a size | B. Skeleton on request |
|---|---|---|
| Agents get it | without knowing of it | only if they know the word |
| Changes what is printed today | yes | no |
| Evidence | the default is what agents use | `--no-ids` is asked for in 99 of 2793 calls |

Recommended: A. The size at which it starts is settled after the choice. The five items read most print 3.4 to 10.5 KB, and the text is cut at 8 KB today.

Two issues that pmo already held are planned with this step: "Allow inline --body text and appending to an item body" and "Page long lists and delivery reports without losing rows".

**Judged by.** The share of reads that an agent cuts, and the reads of one item in one session.

### 2. Guess less

**Why.** An agent that starts cold guesses words, and each wrong guess costs a call. By hand, 4 of about 25 writes failed at the first try. In the sessions, 19 shell calls held a failure.

| Guess | Seen | What pmo wanted |
|---|---|---|
| `--whole` on a search or a list | 3 in sessions | `--limit` |
| `--full` on one item | 1 in sessions | `--whole` |
| `--tags` on an add, `--title` on a list | 1 each in sessions | `--tag`; a list has no such flag |
| `--parent` | by hand | `--in` |
| Text after `--body` | 1 in sessions, 1 by hand | stdin or a file |
| An ID that no item has | 3 in sessions, 1 by hand | pmo names the close one; by hand the ID of a long title was cut at about 33 characters |
| A word that was removed | 3 in sessions | pmo names the new way already |

**What.**

- An unknown flag names the flag of that command that does it. `call.go` has the place: `flagAdvice` answers one case today, and `flagGone` holds the flags that were removed.
- Every read that leaves something out prints all of it for the same word. A summary and an item take `--whole`, and a search and a list take `--limit`.
- A checkpoint whose work was planned with no position names no next work. This is as the help of `plan` says: work new to a checkpoint has no order yet. It cost a second call twice. Whether the first item should take the first place by itself is a small question, and it comes last in this step.

**Judged by.** The failures by kind in the next count, and the same run by hand.

### 3. Hints that are read

**Why.** 730 of 1039 hint lines were the plain-language cue alone. The owner tiered the cue on 2026-12-17, and that worked where it can be counted: writes carry no cue, and agents threw stderr away in 89 of 2793 calls, where it was 29 of 71 before. No reply leaked before or after, so the logs cannot tell a cue that works from one that is not needed. The issue "The plain-language cue alone still makes up most hint lines after tiering" holds the counts.

**What.** The owner's choice:

| | A. Cue on the summary only, for one release | B. A different opening for hints that ask for an action | C. Leave it |
|---|---|---|---|
| Gives an answer | yes: the leaks are counted after it | no | no |
| Changes the output others rely on | less is printed | the opening of a hint changes | no |
| Worst case | a person sees an ID | none | none |

Recommended: A. `hints.go` holds the two wordings, `summaryVoice` and `readVoice`.

**Judged by.** Replies to a person that show an ID or a command, and hint lines that are the cue alone.

### 4. The check names the gaps

**Why.** Two of pmo's three answers to "is what is verified really done" agree, and the third leaves some out.

| Asked | The larger store | pmo's own store |
|---|---|---|
| Item by item | 150 of 342 verified items are not ready | 29 of 614 |
| The summary | 150 | 29 |
| The check of the whole store | nothing, exit 0 | one reminder that names 22 |

- All 150 lack a proof. They came in verified with the first commit, and the reminder leaves such items out on purpose.
- By hand, a verified feature with an open blocker was reported item by item and counted by the summary, and the check of the whole store said nothing. No reminder covers it.
- No verified item has an open blocker in the three stores looked at, 975 items. No harm was seen.

**What.** "Verified while a blocker is open" becomes a reminder, next to the others in `reminders.go`. The issue "Expose a general query filter for verified items with direct gaps", which pmo already held, gives the list behind the count of the summary. pmo still reminds and locks nothing.

**Judged by.** The run by hand: the check of the whole store names the verified feature whose blocker is open.

## How the counts are made

`scripts/fieldcounts` implements the session counter (replacing the deleted `reference/counts.py` prototype used to gather the baseline table below). Run it as:

```sh
pmo -C <store> list --json --select id > <store>.json    # once for each store whose IDs must not leak
go run ./scripts/fieldcounts \
  --sessions ~/.codex/sessions \
  --since "2026-12-19 02:42" --until "2026-12-21 15:12" \
  --ids <one>.json --ids <other>.json
```

The times are local, UTC+8. An event counts by its own time, so the window gives the same numbers on a later day, as long as the sessions are still on the machine.

| It printed | Number |
|---|---|
| Sessions, and those with pmo | 181, 24 |
| Shell calls with pmo, and calls of pmo | 1043, 2793 |
| Shell calls with a failure | 19 |
| Reads of one item: all, cut, as printed, sliced, searched | 896, 469, 282, 77, 68 |
| Hint lines: all, with the cue, the cue alone | 1039, 876, 730 |
| Calls that threw stderr away, and that asked for `--no-ids` | 89, 99 |
| Replies to a person, and those with an ID or a command | 338, 0 |

The other numbers of this brief were read from the stores with pmo, and from the run by hand.

## Not in the plan

- **No gate on closing work.** pmo reminds and never polices.
- **The two lines of a failure stay.** One goes to stderr and one to stdout by decision, and a caller that joins the streams sees both.
- **The page.** Nothing was found. Only its first screen was looked at.
- **The merge rules.** No merge commit was made in these three days, so use did not test them. The run by hand passed.

## What was not checked

- Sessions of Claude Code: the search found none, the reviewing session included, so the counts cover Codex alone.
- Whether a person opened the page, which was written 14 times.
- IDs shorter than 14 characters in the replies.
- Why one session read one item 43 times.
- Clicks and filters on the page.
