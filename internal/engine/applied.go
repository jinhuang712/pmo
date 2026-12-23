package engine

import (
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/views"
)

// Applied is what a run of changes did. Results holds one value for each change, of a type that its change names.
// NewTags and RemovedPlanDocs are for a person to be told, and they are filled also when a change fails.
type Applied struct {
	Results []any
	// AddedUILinks maps surviving stories and screens added by a batch, under their original IDs,
	// to their final outgoing link types.
	AddedUILinks map[string][]string
	// NewTags are the tags that no item had before, each with the tags of the project that are close to it.
	NewTags []NewTag
	// RemovedPlanDocs are the docs of the plan that an older pmo wrote and that this write removed.
	RemovedPlanDocs []string
	// DocsLeft are the docs that this change would have written, left as a newer pmo wrote them.
	DocsLeft []DocResult
	// DocsKept are the docs that this change would have written where a file pmo did not write lies, which it left.
	DocsKept []DocResult
	// DocsForVersion are the docs that the run wrote again only because this pmo writes them otherwise than the older
	// one that wrote them, and not for its changes.
	DocsForVersion []DocResult
	// HasOpenCheckpoint reports whether the resulting store has at least one open checkpoint.
	HasOpenCheckpoint bool
	views.OwnershipGaps
	// References are the links that the run made that ask for an item to be done that is never done.
	References []Reference
	// UnmetEvals maps item/checkpoint IDs transitioned to claimed/verified in this run to their unmet must-pass eval count.
	UnmetEvals map[string]int
	// UnmetTasksets maps item/checkpoint IDs transitioned to claimed/verified in this run to their unpassed taskset IDs.
	UnmetTasksets map[string][]string
	// Format is the version of the format of the store after the run, or 0 when no change was applied.
	Format int
	// ResultNeedsUpgrade maps an item, as the run named it, to the tasksets that the run linked it to as must-pass
	// in a store whose format holds no result on a link: none of their results can be recorded before an upgrade.
	ResultNeedsUpgrade map[string][]string
	// ReadyCheckpoint names an open checkpoint whose delivered work is now 100% verified while required gates remain unpassed.
	ReadyCheckpoint string
	// ReadyCheckpointGates lists the unpassed eval/taskset IDs blocking ReadyCheckpoint.
	ReadyCheckpointGates []string
	// BrokenLinks are the links in bodies that the run broke: each to a file, a heading or an anchor that is not there.
	BrokenLinks []BrokenLink
	// LostLinks are the links in bodies whose heading the run removed, while another heading took its anchor: each
	// still opens, on another heading.
	LostLinks []BrokenLink
	// KeptLinks are the links in bodies that the run wrote again, so that each reaches the file and the heading it
	// reached before.
	KeptLinks []KeptLink
	// Dropped are the results and proofs that the run took off items without being asked, in the order of the run.
	Dropped []Dropped
	// WaitsKept are the waits that an unlink of waits-for left standing, since no link makes them: by place, or as a
	// release waits for what it ships.
	WaitsKept []KeptWait
	// Reopened maps the items sent back from claimed or verified into an active open stage during this run to the status they left.
	Reopened map[string]string
	// Unheld holds the open work that this run claimed, halted or gave a new note while no open item blocks it. A wait that
	// only the note tells holds nothing up, so no summary names it.
	Unheld map[string]bool
}

// KeptWait is a wait that no link makes, which an unlink leaves as it is: From waits for To, Why says why, place or
// shipped.
type KeptWait struct{ From, To, Why string }

// collectUILinks lets batch guidance reflect final links without another read of the project.
func (a *Applied) collectUILinks(changes []Change, after *index.Index) {
	for i, change := range changes {
		if _, ok := change.(Add); !ok {
			continue
		}
		row, ok := a.Results[i].(Row)
		if !ok || (row.Kind != "story" && row.Kind != "screen") {
			continue
		}
		types, exists := finalLinkTypes(after, row)
		if !exists {
			continue
		}
		if a.AddedUILinks == nil {
			a.AddedUILinks = make(map[string][]string)
		}
		a.AddedUILinks[row.ID] = types
	}
}

// An item may have been renamed or removed in the same batch.
func finalLinkTypes(x *index.Index, row Row) ([]string, bool) {
	holders, _ := x.Holders(row.ID)
	if len(holders) != 1 || holders[0].Row.Kind != row.Kind {
		return nil, false
	}
	links, _ := x.LinksOut(holders[0].Row.ID)
	types := make([]string, len(links))
	for i, link := range links {
		types[i] = link.Type
	}
	return types, true
}
