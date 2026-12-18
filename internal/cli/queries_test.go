package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

// Query tables exercise parsing, the engine and output together on a new
// project's format. The e2e suite checks the process and both file formats.
type queryProject struct {
	t   *testing.T
	dir string
}

type queryResult struct {
	code     int
	out, err string
}

func newQueryProject(t *testing.T, batch string) *queryProject {
	t.Helper()
	p := &queryProject{t, t.TempDir()}
	m := store.New()
	m.Pack()
	data, err := m.File()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.WriteAtomic(filepath.Join(p.dir, store.FileName), data); err != nil {
		t.Fatal(err)
	}
	if r := p.invoke(batch, "batch"); r.code != 0 {
		t.Fatal(r.err)
	}
	return p
}

func (p *queryProject) invoke(input string, args ...string) queryResult {
	var out, stderr strings.Builder
	code := Run(args, Env{Dir: p.dir, Stdin: strings.NewReader(input), Stdout: &out, Stderr: &stderr})
	return queryResult{code, out.String(), stderr.String()}
}

func (p *queryProject) pmoOK(args ...string) string {
	p.t.Helper()
	r := p.invoke("", args...)
	if r.code != 0 {
		p.t.Fatalf("pmo %v: exit %d: %s", args, r.code, r.err)
	}
	return r.out
}
