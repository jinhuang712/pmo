# Brief: what three days of 0.2.1 in use showed, and the plan

Proposed on 2026-12-21 by the agent that ran the review. Nothing here is decided until the owner agrees to it.

## Where it comes from

| Source                                                                | Size                                               |
| --------------------------------------------------------------------- | -------------------------------------------------- |
| Codex sessions of two projects that use pmo, 2026-12-19 to 2026-12-21 | 2793 calls of pmo in 1043 shell calls, 24 sessions |
| A run by hand on a new store                                          | about 40 commands: plan, close, edit, batch, merge |
| Reads on the larger of the two stores, and on pmo's own               | 1215 and 970 items                                 |

## The verdict

pmo is a good ledger. It is fast, hard to break, and it merges.

| What          | Seen                                                                                                       |
| ------------- | ---------------------------------------------------------------------------------------------------------- |
| Speed         | the summary of 1215 items takes 0.45 s                                                                     |
| Failures      | 23 of 1043 shell calls                                                                                     |
| Merge         | each branch changed two items and added one; all merged by field, and the one field both changed was named |
| Store         | the check and the docs are clean in both projects after 82 commits to the store                            |
| Page          | 2.45 MB for 1215 items, loaded in 62 ms, no error                                                          |
| Plain replies | 0 of 359 replies to a person show an item ID or a pmo command                                              |

The cost lies in reading and in guessing words. The work below follows that order.

## The plan

```
0 keep the counts ──▶ 1 read less ──▶ 2 guess less ──▶ 3 hints that are read ──▶ 4 the check names the gaps
```

| Step                                      | Size   | Waits for the owner            |
| ----------------------------------------- | ------ | ------------------------------ |
| 0 Keep the counts                         | small  | no                             |
| 1 Read less                               | medium | yes: the shape of the skeleton |
| 2 Guess less                              | small  | no                             |
| 3 Hints that are read                     | small  | yes: how often the cue shows   |
| 4 The check names the gaps | small  | no                             |

### 0. Keep the counts

**Why.** This is the fourth review of pmo in use. Its counts came from scripts that were written for it and are not kept. Every step below is judged by the same counts.

**What.** One script in `scripts/` reads the sessions of an agent and prints the tables of this brief. One taskset says when it is run.

**Judged by.** The script gives the numbers of this brief on the same sessions.

### 1. Read less

**Why.** More than half of the reads of one item were cut by the agent that asked for them.

| How one item was read            | Calls | Of 896 |
| -------------------------------- | ----- | ------ |
| Cut with `head`, `tail` or `sed` | 469   | 52%    |
| As printed                       | 282   | 31%    |
| Sliced by a script               | 73    | 8%     |
| Searched with `grep`             | 58    | 6%     |

- The body is 23% to 41% of what is printed for the five items read most. The rest is links, context, files and proof.
- One session read one item 43 times.
- Bodies are seldom long: 4 of 773 work items pass 8 KB, and 2 of those 4 have no heading. An outline of headings would be empty for them.
- `proof` and the body grow as logs with dated entries, and a reader wants the newest.

**What.** The owner's idea, a skeleton. The first read of an item prints each part as its size and its first line. A part is then read whole by its name. It is a general piece that every read shares, and no read of its own.

|                               | A. Skeleton by default past a size | B. Skeleton on request                      |
| ----------------------------- | ---------------------------------- | ------------------------------------------- |
| Agents get it                 | without knowing of it              | only if they know the word                  |
| Changes what is printed today | yes                                | no                                          |
| Evidence                      | the default is what agents use     | `--no-ids` is asked for in 99 of 2793 calls |

Recommended: A. The size at which it starts is settled after the choice. The five items read most print 3.4 to 10.5 KB.

Two issues that pmo already holds belong here: "Allow inline --body text and appending to an item body" and "Page long lists and delivery reports without losing rows".

**Judged by.** The share of reads that an agent cuts, and the reads of one item in one session.

### 2. Guess less

**Why.** An agent that starts cold guesses words, and each wrong guess costs a call. By hand, 4 of about 25 writes failed at the first try.

| Guess                           | Seen                     | What pmo wanted               |
| ------------------------------- | ------------------------ | ----------------------------- |
| `--whole` on a search or a list | 4 in sessions            | `--limit`                     |
| `--full` on one item            | 1 in sessions            | `--whole`                     |
| `--tags`, `tags=`               | 2 in sessions            | `--tag`                       |
| `--parent`                      | by hand                  | `--in`                        |
| Text after `--body`             | 2 in sessions, 1 by hand | stdin or a file               |
| A word that was removed         | 3 in sessions            | pmo names the new way already |

**What.**

- An unknown flag names the flag of that command that does it.
- Every read that leaves something out prints all of it for the same word.
- Work put in an empty checkpoint gets its place in the order in the same call. Today the summary asks for a second call.

**Judged by.** The failed calls by kind, and the same run by hand.

### 3. Hints that are read

**Why.** 730 of 1039 hint lines were the plain-language cue alone. Agents keep stderr now, and no reply leaked before or after the cue was tiered, so the logs cannot tell a cue that works from one that is not needed. The issue "The plain-language cue alone still makes up most hint lines after tiering" holds the counts.

**What.** The cue stays on the summary and leaves the other reads for one release. The replies are then counted again.

|                                   | A. Cue on the summary only, for one release | B. A different opening for hints that ask for an action | C. Leave it |
| --------------------------------- | ------------------------------------------- | ------------------------------------------------------- | ----------- |
| Gives an answer                   | yes: the leaks are counted after it         | no                                                      | no          |
| Changes the output others rely on | less is printed                             | the opening of a hint changes                           | no          |
| Worst case                        | a person sees an ID                         | none                                                    | none        |

Recommended: A.

**Judged by.** Replies to a person that show an ID or a command, and hint lines that are the cue alone.

### 4. The check names the gaps

**Why.** Two of pmo's three answers to "is what is verified really done" agree, and the third leaves some out.

| Asked                        | The larger store                        | pmo's own store            |
| ---------------------------- | --------------------------------------- | -------------------------- |
| Item by item                 | 150 of 342 verified items are not ready | 29 of 614                  |
| The summary                  | 150                                     | 29                         |
| The check of the whole store | nothing, exit 0                         | one reminder that names 22 |

- All 150 lack a proof. They came in verified with the first commit, and the reminder leaves such items out on purpose.
- By hand, a verified feature with an open blocker was reported item by item and counted by the summary, and the check of the whole store said nothing. No reminder covers it.
- No verified item has an open blocker in the three stores looked at, 975 items. No harm was seen.

**What.** "Verified while a blocker is open" becomes a reminder. The issue "Expose a general query filter for verified items with direct gaps", which pmo already holds, gives the list behind the count of the summary. pmo still reminds and locks nothing.

**Judged by.** The run by hand: the check of the whole store names the verified feature whose blocker is open.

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
