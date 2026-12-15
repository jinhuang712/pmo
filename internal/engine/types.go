package engine

import (
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/merge"
	"github.com/jinhuang712/pmo/internal/pack"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/views"
)

// ValueResult is the key of the value that a link of a type may carry to say what a check came to.
const ValueResult = preset.ValueResult

// TermGroups are the parts of the vocabulary, in the order help lists them.
var TermGroups = preset.TermGroups

// WaitShipped is why a release waits for what it ships, which no link records.
const WaitShipped = views.WaitShipped

// RoleModule is the role of the kind whose items are the modules of a project.
const RoleModule = preset.RoleModule

// Recorded is the fact of a term that someone wrote, as against one that pmo works out or a person weighs.
const Recorded = preset.Recorded

// The values that the engine gives back are those of the packages below it. They are named here, so that a
// caller needs no package but this one.
type (
	// Preset is the set of kinds, statuses and links that the project uses.
	Preset = preset.Preset
	// Term is a word of a project, as help explains it.
	Term = preset.Term
	// Row is one item as the index holds it.
	Row = index.Row
	// Replacement says what replaced a decision or a design rule, and which guidance is current now.
	Replacement = index.Replaced
	// ItemContext is the first read of an item for a session that takes it up, and its parts.
	ItemContext  = views.Context
	ContextItem  = views.ContextItem
	ContextChain = views.ContextChain
	ContextGuide = views.ContextGuide
	ContextCheck = views.ContextCheck
	ContextWork  = views.ContextWork
	// Problem is one rule that the store breaks.
	Problem = index.Problem
	// TagCount is a tag and how many items have it.
	TagCount = index.TagCount
	// TagInventory lists tags with per-kind counts and taxonomy audit signals.
	TagInventory = views.TagInventory
	// Reminder is something the project should do soon.
	Reminder = views.Reminder
	// Reference is a link that asks for an item to be done that is never done.
	Reference = views.Reference
	// BrokenLink is a link in a body to a file, a heading or an anchor that is not there.
	BrokenLink = views.BrokenLink
	// KeptLink is a link in a body that a write wrote again, so that it reaches what it reached before.
	KeptLink = views.KeptLink
	// Refs is how a text shows the IDs and numbers of items, and counts those it shows.
	Refs = views.Refs
	// Hit is an item that holds the words searched for.
	Hit = views.Hit
	// Work is how far the work of a checkpoint is.
	Work = views.Work
	// Stop is one checkpoint on the one road of a project.
	Stop = views.Stop
	// Board is the items by stage.
	Board = views.Board
	// Summary is where the project stands.
	Summary = views.Summary
	// Inbox holds items needing attention or carrying notes.
	Inbox = views.Inbox
	// Few says how many items of each group a text of the summary or the inbox shows.
	Few = views.Few
	// Matrix is the open features by class and effort.
	Matrix = views.Matrix
	// Conflict is a place where a merge could not choose.
	Conflict = merge.Conflict
)

// FormatVersion is the newest version of the format of the store that this engine reads and writes, which is the
// one an upgrade writes. A store keeps the version it has.
const FormatVersion = store.FormatVersion

// PackedVersion is the version of the layout of the packed form that this engine reads and writes.
const PackedVersion = pack.Version

// FormatVersions lists every version of the format that this engine reads and writes, the oldest first.
func FormatVersions() []int {
	var out []int
	for v := store.FirstVersion; v <= store.FormatVersion; v++ {
		out = append(out, v)
	}
	return out
}

// ByFields are the fields that a board may be split by.
var ByFields = views.ByFields

// PageName is the name of the page that is written next to the store when no other is asked for.
const PageName = "pmo.html"

// Preset gives the preset of the project, which names the marks of statuses and kinds.
func (e *Engine) Preset() *Preset { return e.p }

// Cols joins the columns of a line with two spaces, and leaves out the empty ones, such as a hidden reference.
func Cols(cols ...string) string { return views.Cols(cols...) }

// MapRefs puts what fn gives for each [[id]] of a body in its place.
func MapRefs(body string, fn func(id string) string) string { return store.MapRefs(body, fn) }

// NoNumber is the number of an item of a kind that has no numbers.
const NoNumber = index.NoNumber
