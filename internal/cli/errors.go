package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// jsonError is the error object of a failure under --json.
type jsonError struct {
	Code    string        `json:"code"`
	Exit    int           `json:"exit"`
	Message string        `json:"message"`
	Line    int           `json:"line,omitempty"`
	Close   []closeItem   `json:"close,omitempty"`
	Refused []refusedRule `json:"refused,omitempty"`
}

// closeItem is an item that is close to an ID that fits none or several.
type closeItem struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	Title  string `json:"title"`
	// Kind, Status and Parent tell apart the items that share a title, when the reference was a title.
	Kind   string `json:"kind,omitempty"`
	Status string `json:"status,omitempty"`
	Parent string `json:"parent,omitempty"`
}

// refusedRule is one rule of the preset that a change breaks.
type refusedRule struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

// lineError says which line of a batch an error came from. It keeps the error, so that --json can tell its kind.
type lineError struct {
	no  int
	err error
}

func (e *lineError) Error() string {
	_, msg := exitOf(e)
	return msg
}

func (e *lineError) Unwrap() error { return e.err }

// wantsJSON reports whether --json is among the arguments, before a lone `--`. The arguments are not parsed yet, and
// parsing may fail before the flag is read.
func wantsJSON(args []string) bool { return hasFlag(args, "json") }

// hasFlag reports whether the boolean flag of that name is among the arguments, before a lone `--`, and not set false.
func hasFlag(args []string, flag string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		name, value, hasValue := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if !strings.HasPrefix(a, "-") || name != flag {
			continue
		}
		if !hasValue {
			return true
		}
		if on, err := strconv.ParseBool(value); err == nil {
			return on
		}
	}
	return false
}

// describe works out the code, the exit code and the message of a failure, and what else --json says of it.
func describe(err error) jsonError {
	var line int
	if le, ok := errors.AsType[*lineError](err); ok {
		line, err = le.no, le.err
	}
	exit, msg := exitOf(err)
	f := engine.Describe(err)
	out := jsonError{Code: f.Code, Exit: exit, Message: msg, Line: line}
	if f.Message != "" {
		out.Message = f.Message
	}
	if f.Code == engine.CodeFailed && exit == ExitUsage {
		out.Code = engine.CodeUsage
	}
	for _, c := range f.Close {
		out.Close = append(out.Close, closeItem(c))
	}
	for _, r := range f.Refused {
		out.Refused = append(out.Refused, refusedRule(r))
	}
	return out
}

// failedPrefix starts the line on stdout that says a command failed.
const failedPrefix = "pmo: failed: "

// stdoutTail is stdout, which keeps the last byte written, so that the line of a failure starts on a line of its own
// after a result that a command printed in part.
type stdoutTail struct {
	w    *bufio.Writer
	last byte
}

func (t *stdoutTail) Write(p []byte) (int, error) {
	if len(p) > 0 {
		t.last = p[len(p)-1]
	}
	return t.w.Write(p)
}

// sayFailed writes the line on stdout that says a command failed and why: the cause before any details, with
// the line of a batch that failed, on one line however long it is. It comes after anything the command printed.
func sayFailed(out *stdoutTail, err error) {
	d := describe(err)
	// A prefixed diagnostic can follow suggestions. Its indented details are separate.
	msg := strings.TrimSpace(d.Message)
	if i := strings.LastIndex(msg, "\npmo: "); i >= 0 {
		msg = msg[i+1:]
	}
	cause, _, _ := strings.Cut(msg, "\n")
	cause = strings.TrimPrefix(strings.TrimSpace(cause), "pmo: ")
	if d.Line > 0 {
		cause = fmt.Sprintf("line %d: %s", d.Line, cause)
	}
	if out.last != '\n' {
		_, _ = fmt.Fprintln(out)
	}
	_, _ = fmt.Fprintf(out, "%s%s\n", failedPrefix, cause)
}

// printTextFailure says a failure on stderr as the lines "pmo: <message>", and returns the exit code.
func printTextFailure(w io.Writer, err error) int {
	code, msg := exitOf(err)
	_, _ = fmt.Fprintf(w, "pmo: %s\n", msg)
	return code
}

// printJSONFailure says a failure on stderr as one line of JSON, and returns the exit code.
func printJSONFailure(w io.Writer, err error) int {
	d := describe(err)
	// The encoder writes a line, and keeps < and > as they are, since the message is for a reader too.
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(struct {
		Error jsonError `json:"error"`
	}{d}); err != nil {
		_, _ = fmt.Fprintf(w, "pmo: %s\n", d.Message)
	}
	return d.Exit
}
