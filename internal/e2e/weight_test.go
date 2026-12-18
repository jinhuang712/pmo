package e2e

import (
	"slices"
	"strings"
	"testing"
)

// The program links no part of the web stack of Go, no database and no C library in Go. One call into net/http, to
// tell a picture by its bytes, once brought the web stack in, and every command started 1.2 ms later for it. SQLite
// left on 2026-12-10, when the search and the checks came to plain Go: the file went from 14.2 MB to 7.9 MB.
func TestTheProgramLinksNoWebStackAndNoDatabase(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "the dependency graph is independent of the store format")
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	r := run(root, "", "go", "list", "-deps", "./cmd/pmo")
	if r.code != 0 {
		t.Fatalf("go list: %s", r.err)
	}
	deps := strings.Fields(r.out)
	if len(deps) < 100 {
		t.Fatalf("go list named %d packages, which cannot be all of them", len(deps))
	}
	for _, heavy := range []string{"net/http", "net", "crypto/tls", "crypto/x509", "mime/multipart", "database/sql"} {
		if slices.Contains(deps, heavy) {
			t.Errorf("the program links %s; `go list -deps ./cmd/pmo` and `go mod why` say through what", heavy)
		}
	}
	for _, dep := range deps {
		if strings.HasPrefix(dep, "modernc.org/") || strings.Contains(dep, "sqlite") {
			t.Errorf("the program links %s, and pmo uses no SQLite", dep)
		}
	}
}
