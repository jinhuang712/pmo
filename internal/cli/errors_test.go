package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestWantsJSONReadsTheRawArguments(t *testing.T) {
	for _, c := range []struct {
		args []string
		want bool
	}{
		{[]string{"show", "x", "--json"}, true},
		{[]string{"--json", "show", "x"}, true},
		{[]string{"show", "--json=true"}, true},
		{[]string{"show", "-json"}, true},
		{[]string{"show", "--json=false"}, false},
		{[]string{"show", "--", "--json"}, false},
		{[]string{"show", "--jsonl"}, false},
		{[]string{"show", "json"}, false},
		{nil, false},
	} {
		if got := wantsJSON(c.args); got != c.want {
			t.Errorf("wantsJSON(%v) = %v, want %v", c.args, got, c.want)
		}
	}
}

// The line of a failure starts a line of its own after a result printed in part, keeps the cause of a multiline
// error, and names the line of a batch.
func TestTheFailureOnStdoutIsOneLineOfItsOwn(t *testing.T) {
	for _, c := range []struct {
		printed string
		err     error
		want    string
	}{
		{"", fail("no store"), "pmo: failed: no store\n"},
		{"a whole line\n", fail("no store"), "a whole line\npmo: failed: no store\n"},
		{"half a line", fail("no store"), "half a line\npmo: failed: no store\n"},
		{"", errors.New("first\npmo: the cause\n"), "pmo: failed: the cause\n"},
		{"", &lineError{no: 3, err: usageErr("set: bad")}, "pmo: failed: line 3: set: bad\n"},
	} {
		var b strings.Builder
		out := &stdoutTail{w: bufio.NewWriter(&b), last: '\n'}
		_, _ = out.Write([]byte(c.printed))
		sayFailed(out, c.err)
		_ = out.w.Flush()
		if b.String() != c.want {
			t.Errorf("%q then %v: %q, want %q", c.printed, c.err, b.String(), c.want)
		}
	}
}

type failedOutput struct{}

func (failedOutput) Write([]byte) (int, error) { return 0, errors.New("output closed") }

func TestRunReportsFailedOutput(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"version", "--json"}, {"unknown-command"}} {
		var stderr strings.Builder
		code := Run(args, Env{Stdout: failedOutput{}, Stderr: &stderr})
		if args[0] == "unknown-command" {
			if code != ExitUsage {
				t.Errorf("lost original failure: %d %s", code, stderr.String())
			}
			continue
		}
		if code != ExitFail || !strings.Contains(stderr.String(), "output closed") {
			t.Errorf("%v: got %d %s", args, code, stderr.String())
		}
		if args[0] == "version" && !json.Valid([]byte(stderr.String())) {
			t.Errorf("invalid JSON error: %s", stderr.String())
		}
	}
}
