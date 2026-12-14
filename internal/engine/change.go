package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/render"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/views"
)

// Change is one change to the store. Each kind of change is a struct of this package, such as Add, Set and Move.
type Change interface {
	// apply makes the change on the model, which x shows as it was before. It gives back how to read what the
	// change made from the index of the state after it.
	apply(s *session, m *store.Model, x *index.Index) (outcome, error)
	// guarded says whether the change is checked against the rules of the preset.
	guarded() bool
}

// outcome reads what a change made, once it is made.
type outcome func(after *index.Index) (any, error)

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
	// UnmetEvals maps item/checkpoint IDs transitioned to claimed/verified in this run to their unmet must-pass eval count.
	UnmetEvals map[string]int
	// UnmetTasksets maps item/checkpoint IDs transitioned to claimed/verified in this run to their unpassed taskset IDs.
	UnmetTasksets map[string][]string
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
	// Reopened maps the items sent back from claimed or verified into an active open stage during this run to the status they left.
	Reopened map[string]string
}

// NewTag is a tag that is new to the project, and the tags that stand close to it, so that a slip does not make a second tag.
type NewTag struct {
	Tag  string
	Near []TagCount
}

// StepError says which change of a run failed: Index counts from 0.
type StepError struct {
	Index int
	Err   error
}

func (e *StepError) Error() string { return fmt.Sprintf("change %d: %v", e.Index+1, e.Err) }

func (e *StepError) Unwrap() error { return e.Err }

// session is one run of changes under one lock.
type session struct {
	e       *Engine
	applied Applied
	// late holds the bodies of a batch whose references are checked when the batch ends. It is nil outside a batch.
	late *lateRefs
	// checkGates tracks items transitioned to claimed/verified during this run for post-commit gate hint checks.
	checkGates map[string]bool
	// verifiedWork tracks board items transitioned to DoneStatus during this run to detect checkpoints ready for gate review.
	verifiedWork []string
	// wrote are the docs that the store made before the run.
	wrote []string
}

// lateRefs are the items whose body names an item that no change of the batch has made yet, each with the
// change that gave the body. A later change may make the item, so the reference is kept as written until the end.
type lateRefs struct {
	step  int
	owing []lateRef
}

type lateRef struct {
	step int
	id   string
}

// refs checks every [[id]] in a body that a change gives the item id, and writes each with the full ID. In a batch,
// a body with a reference that fits no item yet is taken as it is, and checked when the batch ends.
func (s *session) refs(x *index.Index, id, body string) (string, error) {
	out, err := resolveRefs(x, body)
	if err == nil || s.late == nil {
		return out, err
	}
	s.late.owing = append(s.late.owing, lateRef{step: s.late.step, id: id})
	return out, nil
}

// follow keeps a body that owes its check with the item that holds it, when a change of the batch gives the item
// another ID or merges it into another item: the body is checked where it is at the end, under the ID it has there.
func (s *session) follow(from, to string) {
	if s.late == nil {
		return
	}
	for i := range s.late.owing {
		if s.late.owing[i].id == from {
			s.late.owing[i].id = to
		}
	}
}

// settleRefs checks the bodies that a batch took as they were, now that every change is made. A reference that
// still fits no item fails the change that gave the body. An item that a later change removed owes nothing.
func (s *session) settleRefs(m *store.Model, x *index.Index) error {
	for _, l := range s.late.owing {
		it := m.Items[l.id]
		if it == nil {
			continue
		}
		body, err := resolveRefs(x, it.Body)
		if err != nil {
			return &StepError{Index: l.step, Err: err}
		}
		it.Body = body
	}
	return nil
}

// guard says whether a change is checked against the rules of the preset.
type guard int

const (
	guarded guard = iota
	unguarded
)

// mutation is what a run asks the store to do.
type mutation struct {
	fn    func(m *store.Model, x *index.Index) error
	guard guard
	// allowFile is a path that a doc item may take although a file pmo did not write is there:
	// the file that import has just read.
	allowFile string
}

// Do makes one change in one locked step of the store, and writes the docs again in the same step.
func (e *Engine) Do(ch Change) (Applied, error) {
	s := &session{e: e}
	var show outcome
	after, err := s.mutate(mutation{guard: guardOf(ch), fn: func(m *store.Model, x *index.Index) error {
		var err error
		show, err = ch.apply(s, m, x)
		return err
	}})
	if err != nil {
		return s.applied, err
	}
	defer after.Close()
	v, err := show(after)
	if err != nil {
		return s.applied, err
	}
	s.applied.Results = []any{v}
	return s.applied, nil
}

func guardOf(ch Change) guard {
	if ch.guarded() {
		return guarded
	}
	return unguarded
}

// Batch makes the changes one after the other in one locked step: the store is read once and written once, and
// the docs are written once. A change may use an item that an earlier one made. When one fails, nothing is
// written, and the error is a *StepError that names it.
func (e *Engine) Batch(changes []Change) (Applied, error) {
	s := &session{e: e}
	after, err := s.mutate(mutation{fn: func(m *store.Model, x *index.Index) error {
		return s.runAll(m, x, changes)
	}})
	if err != nil {
		return s.applied, err
	}
	after.Close()
	return s.applied, nil
}

// errTried ends a Try, so that the store is not written.
var errTried = errors.New("tried")

// Try makes the changes as Batch does, and writes nothing. It gives the first failure, but does not check the whole
// run against the rules as Batch does at its end. It is for a caller who has failed to read a change that would
// follow these: what failed first is then known.
func (e *Engine) Try(changes []Change) (Applied, error) {
	s := &session{e: e}
	_, err := s.mutate(mutation{fn: func(m *store.Model, x *index.Index) error {
		if err := s.runAll(m, x, changes); err != nil {
			return err
		}
		return errTried
	}})
	if errors.Is(err, errTried) {
		err = nil
	}
	s.applied.Results = nil
	return s.applied, err
}

// runAll makes each change on the model, one after the other. It checks the rules of the preset after each, to
// name the change that breaks one.
func (s *session) runAll(m *store.Model, x0 *index.Index, changes []Change) error {
	x, owned := x0, false
	release := func() {
		if owned {
			x.Close()
		}
	}
	defer release()
	s.late = &lateRefs{}
	for i, ch := range changes {
		s.late.step = i
		v, next, err := s.runOne(m, x, x0, ch)
		if err != nil {
			return &StepError{Index: i, Err: err}
		}
		release()
		x, owned = next, true
		s.applied.Results = append(s.applied.Results, v)
	}
	return s.settleRefs(m, x)
}

// runOne makes one change of a run, and returns what it made and the index of the model after it.
func (s *session) runOne(m *store.Model, x, first *index.Index, ch Change) (any, *index.Index, error) {
	show, err := ch.apply(s, m, x)
	if err != nil {
		return nil, nil, err
	}
	next, err := index.Build(m, s.e.p)
	if err != nil {
		return nil, nil, err
	}
	if ch.guarded() {
		if err := s.e.refuseNewSince(next, first); err != nil {
			next.Close()
			return nil, nil, err
		}
	}
	v, err := show(next)
	if err != nil {
		next.Close()
		return nil, nil, err
	}
	return v, next, nil
}

// mutate takes the lock, calls fn on the model, and refuses the change when it breaks a rule of the preset
// that the store did not break before, unless the guard is off. The docs are written again in the same step.
// It returns the index of the new state, which the caller closes.
func (s *session) mutate(mu mutation) (*index.Index, error) {
	e := s.e
	path, err := e.storePath()
	if err != nil {
		return nil, err
	}
	var after *index.Index
	var prev []render.File
	fn := func(m *store.Model) error {
		var err error
		after, prev, err = s.applyMutation(path, m, mu)
		return err
	}
	saved := func(*store.Model) error {
		results, err := e.syncDocs(path, after, prev, e.syncModeOf(), mu.allowFile) // the docs follow the store, under the same lock
		results = e.preview.settled(results)
		s.applied.RemovedPlanDocs = e.planDocsRemoved(after, results)
		s.applied.DocsLeft = docsLeft(results)
		s.applied.DocsKept = docsKept(results)
		s.applied.DocsForVersion = forVersion(s.applied.DocsForVersion, results)
		s.applied.HasOpenCheckpoint = hasOpenCheckpoint(after, e.p)
		s.applied.BrokenLinks = stillBroken(after, e.p, filepath.Dir(path), s.applied.BrokenLinks, s.wrote)
		e.tellLinks(s.applied)
		return errors.Join(err, s.finishHintMeta(after))
	}
	err = e.updateStore(path, fn, saved)
	var pe *store.ParseError
	if errors.As(err, &pe) || errors.Is(err, store.ErrVersion) || os.IsNotExist(err) {
		return nil, fail("%w", err)
	}
	if err != nil {
		if after != nil {
			after.Close()
		}
		return nil, err
	}
	return after, nil
}

// docsKept are the results of the docs whose place holds a file that pmo did not write, which it left.
func docsKept(results []DocResult) []DocResult {
	var out []DocResult
	for _, r := range results {
		if r.Action == "hand-written" {
			out = append(out, r)
		}
	}
	return out
}

// docsLeft are the results of the docs that were left as a newer pmo wrote them.
func docsLeft(results []DocResult) []DocResult {
	var out []DocResult
	for _, r := range results {
		if r.Action == "left" {
			out = append(out, r)
		}
	}
	return out
}

// forVersion adds to the docs written for the version alone those of one more step of a run, each once. A doc that a
// later step writes for its change is no longer one of them.
func forVersion(have, results []DocResult) []DocResult {
	for _, r := range results {
		held := slices.IndexFunc(have, func(h DocResult) bool { return h.File == r.File })
		switch {
		case r.ForVersion && held < 0:
			have = append(have, r)
		case r.Action == "wrote" && !r.ForVersion && held >= 0:
			have = slices.Delete(have, held, held+1)
		}
	}
	return have
}

// planDocsRemoved names the docs of the plan that an older pmo wrote and that this write has removed, so that
// a person who finds a file gone knows why.
func (e *Engine) planDocsRemoved(x *index.Index, results []DocResult) []string {
	plan, err := render.Unwritten(x, e.p)
	if err != nil {
		return nil
	}
	var out []string
	for _, r := range results {
		if r.Action == "removed" && slices.Contains(plan, r.File) {
			out = append(out, r.File)
		}
	}
	return out
}

// applyMutation runs the change on the model and checks the result against the
// preset. It also returns the docs the store made before.
func (s *session) applyMutation(storePath string, m *store.Model, mu mutation) (*index.Index, []render.File, error) {
	e := s.e
	before, err := index.Build(m, e.p)
	if err != nil {
		return nil, nil, err
	}
	defer before.Close()
	files, err := render.Render(before, e.p)
	if err != nil {
		return nil, nil, err
	}
	if err := mu.fn(m, before); err != nil {
		return nil, nil, err
	}
	after, err := index.Build(m, e.p)
	if err != nil {
		return nil, nil, err
	}
	if mu.guard == guarded {
		err = e.refuseNewSince(after, before)
		if err == nil {
			err = fileGuard{p: e.p, dir: filepath.Dir(storePath)}.check(before, after, files, mu.allowFile)
		}
	}
	if files == nil {
		files = []render.File{} // a change, whose store made no doc before
	}
	if err == nil {
		s.wrote = render.Names(files)
		after, err = s.keepLinks(m, views.Write{Before: before, After: after, Preset: e.p, Dir: filepath.Dir(storePath), Wrote: s.wrote})
	}
	return after, files, err
}

func presetProblems(x *index.Index) (map[string]bool, error) {
	ps, err := x.Problems()
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, p := range ps {
		if p.Preset {
			known[p.Key()] = true
		}
	}
	return known, nil
}

// refuseNewSince fails when a change made a rule of the preset break that held before it. The problems
// of the state before are looked up only when the state after has a problem of the preset at all.
func (e *Engine) refuseNewSince(after, before *index.Index) error {
	ps, err := after.Problems()
	if err != nil {
		return err
	}
	var found []index.Problem
	for _, p := range ps {
		if p.Preset {
			found = append(found, p)
		}
	}
	if len(found) == 0 {
		return nil
	}
	known, err := presetProblems(before)
	if err != nil {
		return err
	}
	var broken []Problem
	for _, p := range found {
		if !known[p.Key()] {
			broken = append(broken, p)
		}
	}
	if len(broken) > 0 {
		return &Refusal{Broken: broken}
	}
	return nil
}

// Refusal is a change that breaks rules of the preset that held before it. Nothing was written.
type Refusal struct {
	Broken []Problem
}

func (r *Refusal) Error() string {
	lines := make([]string, len(r.Broken))
	for i, p := range r.Broken {
		lines[i] = "refused: " + p.ID + ": " + p.Message
	}
	return strings.Join(lines, "\n")
}

// resolveRefs checks every [[id]] in a body and writes it with the full ID.
func resolveRefs(x *index.Index, body string) (string, error) {
	var firstErr error
	out := store.MapRefs(body, func(ref string) string {
		id, err := x.Resolve(ref)
		if err != nil {
			if firstErr == nil {
				firstErr = bodyRefError(ref, err)
			}
			return "[[" + ref + "]]"
		}
		return "[[" + id + "]]"
	})
	return out, firstErr
}

// bodyRefError says that a reference in a body fits no single item, with the cause on its last line, and how two items
// that name each other are added and how a body quotes a reference as text.
func bodyRefError(ref string, err error) error {
	re, ok := errors.AsType[*index.ResolveError](err)
	if !ok {
		return fail("in the body, [[%s]]: %w", ref, err)
	}
	in := *re
	in.Where = "in the body, [[" + ref + "]]"
	if !in.Ambiguous {
		in.Then = "to name an item that is not added yet, add both in one batch, or add this one without the reference " +
			"and edit it in after; to quote a reference as text, put it in a code span, such as `[[" + ref + "]]`"
	}
	return failBecause(&in, "%s", in.Error())
}

// vanished is the error of an item that a change made and that the state after it does not hold.
func vanished(id string) error { return fail("item %s vanished", id) }

// rowOf reads an item from the state after a change.
func rowOf(x *index.Index, id string) (Row, error) {
	r, ok, err := x.Get(id)
	if err != nil || !ok {
		return Row{}, vanished(id)
	}
	return r, nil
}
