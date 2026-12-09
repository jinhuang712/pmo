package e2e

import (
	"slices"
	"strings"
	"testing"
)

// The program links no part of the web stack of Go. One call into net/http, to tell a picture by its bytes, once
// brought all of it in: the file was 2 MB larger, and every command started 1.2 ms later, a quarter of the time of a
// pmo that only prints its version.
func TestTheProgramLinksNoWebStack(t *testing.T) {
	t.Parallel()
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
	for _, heavy := range []string{"net/http", "crypto/tls", "crypto/x509", "mime/multipart"} {
		if slices.Contains(deps, heavy) {
			t.Errorf("the program links %s; `go list -deps ./cmd/pmo` and `go mod why` say through what", heavy)
		}
	}
}
