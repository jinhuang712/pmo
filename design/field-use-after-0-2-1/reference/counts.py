#!/usr/bin/env python3
"""Count how agents used pmo, from the sessions they left on this machine.

This is the reference for the counts of BRIEF.md, kept so that the kept tool of step 0 can be checked against it.
It reads Codex sessions alone (rollout-*.jsonl). It names no project: the folder and the stores are arguments.

    python3 counts.py --sessions ~/.codex/sessions --since "2026-12-19 02:42" --until "2026-12-21 15:12" \
        --ids a.json --ids b.json

--ids takes the output of `pmo list --json --select id` of a store whose IDs must not show in a reply to a person.

How each thing is counted:

- window         an event counts when its own time lies between --since and --until, both local time
- session        a rollout file with at least one event in the window
- shell call     one tool call whose input holds pmo and a word after it, with the output it got; the word may be
                 no command, as in a try at one that pmo refused or in a sentence, and such words are listed apart
- call of pmo    the word pmo, its global flags and a known command, where pmo is a word of its own
- its text       from there to the next `;`, new line, backtick, `&&`, `||` or call of pmo; its pipes belong to it
- failed         a line of output that starts `pmo: failed:`
- read of one    a call of `show`; cut, when its first pipe is head, tail, sed, cut or awk; searched, when it is grep
  item           or rg; sliced, when it is python3; as printed otherwise
- hint line      a line of output that starts `pmo: hint:`; the cue is `reply to humans in plain titles`
- reply          a message of the assistant in the phase final_answer
- leak           a reply that holds an ID of 14 characters or more with two hyphens or more, or a pmo command
"""

import argparse
import collections
import json
import os
import re
import sys
import time

COMMANDS = (
    "add set edit import rename move order plan link unlink merge tag untag attach detach rm batch show list tree "
    "find history diff summary dashboard render docs uiux init check conflicts upgrade text replace version skills help"
).split()
GLOBAL = r"(?:\s+(?:-C\s+\S+|--json|--no-ids))*"
CALL = re.compile(r"(?<![\w/.-])pmo(" + GLOBAL + r")\s+(" + "|".join(COMMANDS) + r")\b")
LOOSE = re.compile(r"(?<![\w/.-])pmo" + GLOBAL + r"\s+([a-z][a-z-]*)")
SHOW = re.compile(r"(?<![\w/.-])pmo" + GLOBAL + r"\s+show\s([^;`\n&]*)")
ADD = re.compile(r"(?<![\w/.-])pmo" + GLOBAL + r"\s+add\s+([a-z]+)")
END = re.compile(r";|\n|`|&&|\|\|")
CUE = "reply to humans in plain titles"
CUE_ALONE = re.compile(r"pmo: hint: reply to humans in plain titles \(no IDs/CLI\)\\?$")
COMMAND_IN_REPLY = re.compile(r"pmo (show|list|set|add|plan|tree|check|render)\b|project\.pmo")
PIPES = {
    "head": "cut",
    "tail": "cut",
    "sed": "cut",
    "cut": "cut",
    "awk": "cut",
    "grep": "searched",
    "rg": "searched",
    "python3": "sliced",
}
FOLLOWED = {
    "unplanned open": r"pmo[^;\n]*\s(plan\s|list[^;\n]*--owner :none)",
    "rule/doc updated": r"pmo[^;\n]*\sadd\s+(decision|issue|bug)",
    "spotted a gap": r"pmo[^;\n]*\sadd\s+(issue|bug|feature)",
    "unplanned item": r"pmo[^;\n]*\splan\s",
}
FAILED = "pmo: failed:"
HINT = "pmo: hint:"
ID_LENGTH = 14  # characters; a shorter ID is too often a plain word of a reply
ID_HYPHENS = 2
NEXT_CALLS = 10  # shell calls after a hint in which the act it asks for is looked for
TO_THE_SECOND = 19  # characters of the time of an event, without its fraction
LINE_HEAD = 200  # characters of a line, enough to tell an event with a payload
KEY_WIDTH = 70  # characters of a failure or a hint that tell its kind


class Tally:
    """Every count of one run."""

    def __init__(self):
        self.sessions = self.with_pmo = self.shell = self.calls = 0
        self.failed_lines = self.failed_calls = 0
        self.thrown = self.plain = 0
        self.hints = self.with_cue = self.cue_alone = 0
        self.replies = self.leaks = self.commands_shown = 0
        self.command = collections.Counter()
        self.no_command = collections.Counter()
        self.added = collections.Counter()
        self.failure = collections.Counter()
        self.hint = collections.Counter()
        self.reads = collections.Counter()
        self.asked = collections.Counter()
        self.read_of = collections.Counter()
        self.seen = collections.Counter()
        self.acted = collections.Counter()


def utc(local):
    """The time of an event, as a session writes it, for a local "YYYY-MM-DD HH:MM"."""
    return time.strftime("%Y-%m-%dT%H:%M:%S", time.gmtime(time.mktime(time.strptime(local, "%Y-%m-%d %H:%M"))))


def text_of(value):
    """The text of an input or an output, which a session holds as text or as parts."""
    return value if isinstance(value, str) else json.dumps(value, ensure_ascii=False)


def read(path, since, until):
    """The shell calls that hold pmo, in order, the final replies, and whether any event lies in the window."""
    pending, calls, replies, any_event = {}, [], [], False
    with open(path, errors="replace") as lines:
        for line in lines:
            if '"payload"' not in line[:LINE_HEAD]:
                continue
            try:
                event = json.loads(line)
            except ValueError:
                continue
            inside = since <= event.get("timestamp", "")[:TO_THE_SECOND] <= until
            any_event = any_event or inside
            payload = event.get("payload", {})
            kind = payload.get("type")
            if kind in ("custom_tool_call", "function_call") and inside:
                text = text_of(payload.get("input") or payload.get("arguments") or "")
                if LOOSE.search(text):
                    pending[payload.get("call_id")] = text
            elif kind in ("custom_tool_call_output", "function_call_output"):
                text = pending.pop(payload.get("call_id"), None)
                if text is not None:
                    calls.append((text, text_of(payload.get("output")).replace("\\n", "\n")))
            elif kind == "message" and inside and payload.get("role") == "assistant":
                if payload.get("phase") == "final_answer":
                    parts = payload.get("content", [])
                    replies.append(" ".join(c.get("text", "") for c in parts if isinstance(c, dict)))
    return calls, replies, any_event


def invocations(text):
    """Each call of pmo in the input of one shell call, with its own pipes and redirects."""
    starts = [m.start() for m in CALL.finditer(text)]
    for i, start in enumerate(starts):
        end = starts[i + 1] if i + 1 < len(starts) else len(text)
        yield END.split(text[start:end])[0]


def how_read(call):
    """What a call of show asked for, and what the agent did with what it printed."""
    head, _, rest = call.partition("|")
    select = re.search(r"--select\s+(\S+)", head)
    what = "whole" if "--whole" in head else "default"
    if select:
        what = "the body" if "body" in select.group(1) else "fields"
    first = rest.split()[0] if rest.split() else ""
    return what, PIPES.get(first, "as printed")


def count_input(t, session, text):
    """Count what the input of one shell call asked of pmo."""
    for m in LOOSE.finditer(text):
        (t.command if m.group(1) in COMMANDS else t.no_command)[m.group(1)] += 1
    for m in ADD.finditer(text):
        t.added[m.group(1)] += 1
    for call in invocations(text):
        t.calls += 1
        t.thrown += bool(re.search(r"2>\s*/dev/null", call))
        t.plain += "--no-ids" in call.split("|")[0]
    for m in SHOW.finditer(text):
        what, how = how_read(m.group(0))
        t.reads[how] += 1
        t.asked[what + ", " + how] += 1
        for word in m.group(1).split("|")[0].split():
            if re.fullmatch(r"[a-z0-9][a-z0-9-]+", word) and word not in ("title", "body", "summary"):
                t.read_of[(session, word)] += 1


def count_output(t, out):
    """Count the failures and the hints that pmo printed in one shell call."""
    lines = [line.strip() for line in out.split("\n")]
    fails = [line for line in lines if line.startswith(FAILED)]
    t.failed_lines += len(fails)
    t.failed_calls += bool(fails)
    for line in fails:
        t.failure[re.sub(r'\\?"[^"]*"', "<name>", line[len(FAILED) + 1 :])[:KEY_WIDTH]] += 1
    for line in lines:
        if line.startswith(HINT):
            t.hints += 1
            t.with_cue += CUE in line
            t.cue_alone += bool(CUE_ALONE.match(line))
            t.hint[re.sub(r"\d+", "N", line[len(HINT) + 1 :])[:KEY_WIDTH]] += 1


def count_session(t, session, calls, replies, ids):
    """Count one session: its shell calls, what followed its hints, and its replies to a person."""
    t.with_pmo += bool(calls)
    t.shell += len(calls)
    for i, (text, out) in enumerate(calls):
        count_input(t, session, text)
        count_output(t, out)
        for key, act in FOLLOWED.items():
            if key in out:
                t.seen[key] += 1
                t.acted[key] += any(re.search(act, later) for later, _ in calls[i + 1 : i + 1 + NEXT_CALLS])
    for text in replies:
        t.replies += 1
        t.leaks += any(i in text for i in ids)
        t.commands_shown += bool(COMMAND_IN_REPLY.search(text))


def table(title, rows, total=None):
    """The lines of rows of a name and a count, with the share of a total when one is given."""
    lines = ["", title]
    for name, count in rows:
        share = "  %3d%%" % round(100 * count / total) if total else ""
        lines.append("  %6d%s  %s" % (count, share, name))
    return lines


def report(t, ids, top):
    """The text of every table of the run."""
    total = sum(t.command.values())
    show = sum(t.reads.values())
    most = [(item, n) for (_, item), n in t.read_of.most_common(top)]
    found = (t.replies, len(ids), t.leaks, t.commands_shown)
    lines = ["sessions %d, with pmo %d; shell calls with pmo %d; calls of pmo %d" % (t.sessions, t.with_pmo, t.shell, total)]
    lines += table("calls by command", t.command.most_common(), total)
    lines += table("words after pmo that are no command", t.no_command.most_common(10))
    lines += table("items added by kind", t.added.most_common())
    lines += ["", "failed: %d lines in %d of %d shell calls" % (t.failed_lines, t.failed_calls, t.shell)]
    lines += table("failures", t.failure.most_common(25))
    lines += table("how one item was read (%d reads)" % show, t.reads.most_common(), show)
    lines += table("what was asked for and how it was read", t.asked.most_common(), show)
    lines += table("the items read most in one session", most)
    lines += ["", "hint lines %d, with the cue %d, the cue alone %d" % (t.hints, t.with_cue, t.cue_alone)]
    lines += table("hints", t.hint.most_common(12), t.hints)
    lines += ["", "of %d calls: stderr thrown away in %d, --no-ids in %d" % (t.calls, t.thrown, t.plain)]
    lines += ["", "a hint, and the act it asks for within the next %d shell calls of the session" % NEXT_CALLS]
    lines += ["  %6d  %6d  %s" % (t.seen[key], t.acted[key], key) for key in FOLLOWED]
    lines += ["", "replies to a person %d; with an ID of %d looked for: %d; with a pmo command: %d" % found]
    return "\n".join(lines) + "\n"


def arguments():
    """The arguments of the command line."""
    arg = argparse.ArgumentParser(description="Count how agents used pmo, from the sessions they left.")
    arg.add_argument("--sessions", required=True, help="the folder of the sessions")
    arg.add_argument("--since", required=True, help='"YYYY-MM-DD HH:MM", local time')
    arg.add_argument("--until", required=True, help='"YYYY-MM-DD HH:MM", local time')
    arg.add_argument("--ids", action="append", default=[], help="output of pmo list --json --select id; may repeat")
    arg.add_argument("--top", type=int, default=5, help="how many of the items read most to print")
    return arg.parse_args()


def main():
    """Read the sessions of the folder and print the counts of the window."""
    a = arguments()
    since, until = utc(a.since), utc(a.until)
    ids = set()
    for path in a.ids:
        with open(path) as rows:
            ids |= {r["id"] for r in json.load(rows) if len(r.get("id", "")) >= ID_LENGTH and r["id"].count("-") >= ID_HYPHENS}
    t = Tally()
    for folder, _, names in os.walk(os.path.expanduser(a.sessions)):
        for name in sorted(names):
            if name.endswith(".jsonl"):
                calls, replies, any_event = read(os.path.join(folder, name), since, until)
                t.sessions += any_event
                count_session(t, name, calls, replies, ids)
    sys.stdout.write(report(t, ids, a.top))


if __name__ == "__main__":
    main()
