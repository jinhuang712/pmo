package engine

import (
	"errors"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/pack"
	"github.com/jinhuang712/pmo/internal/store"
)

// The stable codes of a failure, as CLI.md lists them.
const (
	CodeUsage     = "usage"
	CodeNotFound  = "not-found"
	CodeAmbiguous = "ambiguous"
	CodeRefused   = "refused"
	CodeDamaged   = "damaged"
	CodeUnmerged  = "unmerged"
	CodeNoStore   = "no-store"
	CodeFailed    = "failed"
)

// CloseItem is an item that is close to an ID that fits none or several items. Number is as a list prints it.
type CloseItem struct {
	ID     string
	Number string
	Title  string
	// Kind, Status and Parent are set when the reference was a title that several items have.
	Kind, Status, Parent string
}

// BrokenRule is one rule of the preset that a change breaks.
type BrokenRule struct {
	ID      string
	Message string
}

// Failure is what a failure is, for a caller that says it as data: its code and the facts behind it.
type Failure struct {
	Code string
	// Message is set where it is not the text of the error: the message of the error without the items that are close,
	// or the rules that a refusal broke on one line.
	Message string
	Close   []CloseItem
	Refused []BrokenRule
}

// Describe classifies an error by its type, and never by its text. An error that is none of the kinds is CodeFailed, and
// a request that is wrong in itself is CodeUsage.
func Describe(err error) Failure {
	switch {
	case isA[*index.ResolveError](err):
		return describeResolve(err)
	case isA[*Refusal](err):
		return describeRefusal(err)
	case isA[*pack.FormatError](err):
		return Failure{Code: CodeDamaged}
	case errors.Is(err, ErrUnmerged):
		return Failure{Code: CodeUnmerged}
	case errors.Is(err, store.ErrNoStore):
		return Failure{Code: CodeNoStore}
	}
	if IsUsage(err) {
		return Failure{Code: CodeUsage}
	}
	return Failure{Code: CodeFailed}
}

func isA[T error](err error) bool {
	_, ok := errors.AsType[T](err)
	return ok
}

func describeResolve(err error) Failure {
	re, _ := errors.AsType[*index.ResolveError](err)
	f := Failure{Code: CodeNotFound, Message: re.Message()}
	if re.Ambiguous {
		f.Code = CodeAmbiguous
	}
	for _, r := range re.Close {
		ci := CloseItem{ID: r.ID, Number: r.NumberOrMark(), Title: r.Title}
		if re.Title {
			ci.Kind, ci.Status, ci.Parent = r.Kind, r.Status, r.Parent
		}
		f.Close = append(f.Close, ci)
	}
	return f
}

func describeRefusal(err error) Failure {
	r, _ := errors.AsType[*Refusal](err)
	f := Failure{Code: CodeRefused}
	lines := make([]string, len(r.Broken))
	for i, p := range r.Broken {
		f.Refused = append(f.Refused, BrokenRule{ID: p.ID, Message: p.Message})
		lines[i] = "refused: " + p.ID + ": " + p.Message
	}
	f.Message = strings.Join(lines, "; ")
	return f
}
