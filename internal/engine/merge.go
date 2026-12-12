package engine

import (
	"bytes"
	"errors"
	"os"

	"github.com/jinhuang712/pmo/internal/merge"
	"github.com/jinhuang712/pmo/internal/render"
	"github.com/jinhuang712/pmo/internal/store"
)

// MergeStore is the merge driver of git for the store: it merges three versions of project.pmo item by item and
// writes the result over ours. It gives the places where it could not choose.
func MergeStore(basePath, oursPath, theirsPath string) ([]Conflict, error) {
	var data [3][]byte
	for i, p := range []string{basePath, oursPath, theirsPath} {
		var err error
		if data[i], err = store.ReadCapped(p); err != nil {
			return nil, readFailure(err)
		}
	}
	out, conflicts, err := merge.Merge(data[0], data[1], data[2])
	if err != nil {
		return nil, &MergeError{Err: err}
	}
	if err := store.WriteAtomic(oursPath, out); err != nil {
		return nil, fail("%w", err)
	}
	return conflicts, nil
}

// MergeDoc is the merge driver of git for a generated doc: it merges three versions line by line and writes the
// result over ours. Where both sides changed the same lines it fails and leaves ours, since the doc can be written
// again from the store. The last line, which names the version of pmo that wrote the doc, is no line of the text: the
// merged doc names the newest version of the three, so that two branches written by two versions never conflict there.
func MergeDoc(basePath, oursPath, theirsPath string) error {
	base, err := store.ReadCapped(basePath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	ours, err := store.ReadCapped(oursPath)
	if err != nil {
		return err
	}
	theirs, err := store.ReadCapped(theirsPath)
	if err != nil {
		return err
	}
	base, _ = unstampDoc(base)
	ours, byOurs := unstampDoc(ours)
	theirs, byTheirs := unstampDoc(theirs)
	out, conflict, err := merge.Text(base, ours, theirs)
	if err != nil {
		return err
	}
	if conflict {
		return errors.New("both sides changed the same lines")
	}
	by := byOurs
	if newerThan(byTheirs, by) || by == "" {
		by = byTheirs
	}
	return store.WriteAtomic(oursPath, stampDoc(out, by))
}

// MergeAttrs is the git merge driver for .gitattributes: outside the managed doc block it merges lines as text, and
// inside the block it performs a three-way set merge of generated doc paths.
func MergeAttrs(basePath, oursPath, theirsPath string) (clean bool, err error) {
	base, ours, theirs, err := readThree(basePath, oursPath, theirsPath)
	if err != nil {
		return false, err
	}
	docs := render.MergeBlockDocs(render.BlockDocs(base), render.BlockDocs(ours), render.BlockDocs(theirs))
	outside, conflict, err := mergeOutside(render.StripBlock(base), render.StripBlock(ours), render.StripBlock(theirs))
	if err != nil {
		return false, err
	}
	return !conflict, store.WriteAtomic(oursPath, render.ApplyBlock(outside, docs))
}

func readThree(basePath, oursPath, theirsPath string) (base, ours, theirs []byte, err error) {
	base, err = store.ReadCapped(basePath)
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, nil, err
	}
	if ours, err = store.ReadCapped(oursPath); err != nil {
		return nil, nil, nil, err
	}
	if theirs, err = store.ReadCapped(theirsPath); err != nil {
		return nil, nil, nil, err
	}
	return base, ours, theirs, nil
}

func mergeOutside(base, ours, theirs []byte) ([]byte, bool, error) {
	switch {
	case bytes.Equal(ours, theirs) || bytes.Equal(base, theirs):
		return ours, false, nil
	case bytes.Equal(base, ours):
		return theirs, false, nil
	default:
		return merge.Text(base, ours, theirs)
	}
}

// MergeError is three versions of the store that could not be merged at all, such as one that cannot be read.
type MergeError struct{ Err error }

func (e *MergeError) Error() string { return e.Err.Error() }

func (e *MergeError) Unwrap() error { return e.Err }

// readFailure is the failure of reading a file for a merge: the file that is over its limit as it is, since that is a failure of
// usage, and any other as a failure.
func readFailure(err error) error {
	if _, ok := errors.AsType[*store.TooLargeError](err); ok {
		return err
	}
	return fail("%w", err)
}

// IsUsage reports whether a failure is a request that is wrong in itself: one that was made so, or a file over its limit.
func IsUsage(err error) bool {
	if e, ok := errors.AsType[*Error](err); ok && e.Usage {
		return true
	}
	return isA[*store.TooLargeError](err)
}
