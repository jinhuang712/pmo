package engine

// Applied is what a run of changes did. Results holds one value for each change, of a type that its change names.
// NewTags and RemovedPlanDocs are for a person to be told, and they are filled also when a change fails.
type Applied struct {
	Results []any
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
	// Unplanned holds the items the run added that no checkpoint delivers, directly or through an item above them, by
	// the rule of pmo list --open --schedulable true --owner :none, as the store stands when the run ends. It is filled only when a checkpoint is open.
	// Each names the checkpoint that the item sits under, which is not its work until that checkpoint delivers it, or
	// "" when it sits under none.
	Unplanned map[string]string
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
	// WaitsKept are the waits that an unlink of waits-for left standing, since no link makes them: by place, or as a
	// release waits for what it ships.
	WaitsKept []KeptWait
	// Reopened maps the items sent back from claimed or verified into an active open stage during this run to the status they left.
	Reopened map[string]string
}

// KeptWait is a wait that no link makes, which an unlink leaves as it is: From waits for To, Why says why, place or
// shipped.
type KeptWait struct{ From, To, Why string }
