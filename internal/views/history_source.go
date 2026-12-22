package views

import (
	"slices"
	"sync"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/store"
)

// HistorySource reads item timestamps and historical store snapshots lazily from git.
type HistorySource struct {
	Times    func() map[string]*history.Times
	Stores   func(commits []string) map[string]*store.Model
	InGit    func() bool
	Unmerged func() bool
	Ancestor func(earlier, later string) (included, known bool)
}

// MemoHistory keeps every answer, so that callers sharing one HistorySource put each question to git once.
func MemoHistory(src HistorySource) HistorySource {
	var done bool
	var cached map[string]*history.Times
	return HistorySource{
		Times: func() map[string]*history.Times {
			if !done {
				done = true
				if src.Times != nil {
					cached = src.Times()
				}
			}
			return cached
		},
		Stores:   memoStores(src.Stores),
		Ancestor: memoAncestor(src.Ancestor),
		InGit:    memoBool(src.InGit),
		Unmerged: memoBool(src.Unmerged),
	}
}

// memoStores reads the store of each commit once. A read that git failed is not kept, and gives nil as the read does.
func memoStores(fn func([]string) map[string]*store.Model) func([]string) map[string]*store.Model {
	if fn == nil {
		return nil
	}
	known := knownStores{}
	return func(commits []string) map[string]*store.Model {
		if missing := known.missing(commits); len(missing) > 0 {
			read := fn(missing)
			if read == nil {
				return nil
			}
			known.keep(missing, read)
		}
		return known.of(commits)
	}
}

// knownStores are the stores that were read, by commit. A commit with no readable store has nil.
type knownStores map[string]*store.Model

func (k knownStores) missing(commits []string) []string {
	return slices.DeleteFunc(slices.Clone(commits), func(c string) bool {
		_, ok := k[c]
		return ok
	})
}

func (k knownStores) keep(commits []string, read map[string]*store.Model) {
	for _, c := range commits {
		k[c] = read[c]
	}
}

func (k knownStores) of(commits []string) map[string]*store.Model {
	out := make(map[string]*store.Model, len(commits))
	for _, c := range commits {
		if m := k[c]; m != nil {
			out[c] = m
		}
	}
	return out
}

func memoAncestor(fn func(earlier, later string) (bool, bool)) func(earlier, later string) (bool, bool) {
	if fn == nil {
		return nil
	}
	type ans struct {
		included bool
		known    bool
	}
	var mu sync.Mutex
	cache := map[[2]string]ans{}
	return func(earlier, later string) (bool, bool) {
		key := [2]string{earlier, later}
		mu.Lock()
		got, ok := cache[key]
		mu.Unlock()
		if ok {
			return got.included, got.known
		}
		included, known := fn(earlier, later)
		mu.Lock()
		cache[key] = ans{included: included, known: known}
		mu.Unlock()
		return included, known
	}
}

func memoBool(fn func() bool) func() bool {
	if fn == nil {
		return nil
	}
	var once sync.Once
	var val bool
	return func() bool {
		once.Do(func() { val = fn() })
		return val
	}
}
