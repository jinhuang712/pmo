"""Check counts.py on a session made for the test: python3 -m unittest discover design/field-use-after-0-2-1/reference"""

import json
import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import counts  # noqa: E402  the folder of this file has to be on the path first

SINCE, UNTIL = "2026-01-02T00:00:00", "2026-01-03T00:00:00"
LEAKED = "the-first-import-works"


def event(when, **payload):
    return json.dumps({"timestamp": when + ".000Z", "payload": payload})


def call(when, call_id, text, out):
    """A shell call of a session and the output it got, as two events."""
    asked = event(when, type="custom_tool_call", call_id=call_id, input=text)
    return [asked, event(when, type="custom_tool_call_output", call_id=call_id, output=out)]


def reply(when, text):
    part = {"type": "output_text", "text": text}
    return event(when, type="message", role="assistant", phase="final_answer", content=[part])


SESSION = (
    call(
        "2026-01-02T10:00:00",
        "a",
        "pmo show first-item --select body | head -5; pmo list --open 2>/dev/null && pmo find x --whole",
        "pmo: hint: reply to humans in plain titles (no IDs/CLI)\npmo: failed: find: unknown flag --whole\n",
    )
    + call(
        "2026-01-02T10:01:00",
        "b",
        "pmo --no-ids summary\npmo show first-item second-item | grep status",
        "pmo: hint: 2 unplanned open — run pmo list --open --schedulable true --owner :none; reply to humans in plain titles\n",
    )
    + call("2026-01-02T10:02:00", "c", "pmo plan first-item --in the-checkpoint", "")
    + call("2026-01-02T10:03:00", "d", "ls; pmo files", "")
    + call("2026-01-02T10:03:30", "f", "ls; echo no call of it here", "")
    + call("2026-01-01T10:00:00", "e", "pmo show before-the-window", "")
    + [
        reply("2026-01-02T10:04:00", "The first import works now."),
        reply("2026-01-02T10:05:00", "See " + LEAKED + " and run pmo show on it."),
        reply("2026-01-01T10:05:00", "Before the window: " + LEAKED),
    ]
)


class CountsOfOneSession(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.path = os.path.join(folder.name, "rollout-made-for-the-test.jsonl")
        with open(self.path, "w") as out:
            out.write("\n".join(SESSION) + "\n")
        calls, replies, self.any_event = counts.read(self.path, SINCE, UNTIL)
        self.t = counts.Tally()
        counts.count_session(self.t, "one", calls, replies, {LEAKED})

    def test_the_window_keeps_what_lies_in_it(self):
        self.assertTrue(self.any_event)
        self.assertEqual(self.t.shell, 4)
        self.assertEqual(self.t.calls, 6)
        self.assertEqual(dict(self.t.no_command), {"files": 1})
        self.assertEqual(self.t.replies, 2)

    def test_calls_are_counted_by_command(self):
        self.assertEqual(dict(self.t.command), {"show": 2, "list": 1, "find": 1, "summary": 1, "plan": 1})
        self.assertEqual(self.t.thrown, 1)
        self.assertEqual(self.t.plain, 1)

    def test_a_read_of_one_item_is_told_by_its_first_pipe(self):
        self.assertEqual(dict(self.t.reads), {"cut": 1, "searched": 1})
        self.assertEqual(dict(self.t.asked), {"the body, cut": 1, "default, searched": 1})
        self.assertEqual(self.t.read_of[("one", "first-item")], 2)
        self.assertEqual(self.t.read_of[("one", "second-item")], 1)

    def test_failures_and_hints_are_lines_of_the_output(self):
        self.assertEqual((self.t.failed_lines, self.t.failed_calls), (1, 1))
        self.assertEqual(dict(self.t.failure), {"find: unknown flag --whole": 1})
        self.assertEqual((self.t.hints, self.t.with_cue, self.t.cue_alone), (2, 2, 1))

    def test_a_hint_is_followed_when_its_act_comes_in_the_next_calls(self):
        self.assertEqual((self.t.seen["unplanned open"], self.t.acted["unplanned open"]), (1, 1))

    def test_a_reply_leaks_by_an_id_or_by_a_command(self):
        self.assertEqual((self.t.leaks, self.t.commands_shown), (1, 1))

    def test_the_report_says_the_counts_in_lines(self):
        lines = counts.report(self.t, {LEAKED}, 1).split("\n")
        self.assertEqual(lines[0], "sessions 0, with pmo 1; shell calls with pmo 4; calls of pmo 6")
        self.assertIn("       2   33%  show", lines)
        self.assertIn("failed: 1 lines in 1 of 4 shell calls", lines)
        self.assertIn("       1   50%  cut", lines)
        self.assertIn("hint lines 2, with the cue 2, the cue alone 1", lines)
        self.assertIn("of 6 calls: stderr thrown away in 1, --no-ids in 1", lines)
        self.assertIn("replies to a person 2; with an ID of 1 looked for: 1; with a pmo command: 1", lines)


class PartsOfACall(unittest.TestCase):
    def test_a_call_ends_at_the_next_command_and_keeps_its_pipes(self):
        text = "pmo list --open | wc -l && pmo show an-item 2>/dev/null; echo pmo"
        self.assertEqual(list(counts.invocations(text)), ["pmo list --open | wc -l ", "pmo show an-item 2>/dev/null"])

    def test_what_was_asked_and_how_it_was_read(self):
        self.assertEqual(counts.how_read("pmo show a --select status,proof"), ("fields", "as printed"))
        self.assertEqual(counts.how_read("pmo show a --whole | python3 cut.py"), ("whole", "sliced"))
        self.assertEqual(counts.how_read("pmo show a --json --select body | tail -3"), ("the body", "cut"))

    def test_a_local_time_becomes_the_time_a_session_writes(self):
        os.environ["TZ"] = "Asia/Shanghai"
        counts.time.tzset()
        self.assertEqual(counts.utc("2026-12-19 02:42"), "2026-12-18T18:42:00")


if __name__ == "__main__":
    unittest.main()
