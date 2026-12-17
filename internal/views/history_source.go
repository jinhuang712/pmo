package views

import (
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

// MemoHistory caches Times once so callers sharing one HistorySource avoid repeated git log walks.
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
		Stores:   src.Stores,
		Ancestor: memoAncestor(src.Ancestor),
		InGit:    memoBool(src.InGit),
		Unmerged: memoBool(src.Unmerged),
	}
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
