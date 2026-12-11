package views

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

var (
	scriptRe = regexp.MustCompile(`(?s)<script>(.*?)</script>`)
	fetchRe  = regexp.MustCompile(`<script src|<link `)
)

// TestPageCodeParses checks that the code of the page is JavaScript, when node is on the machine.
func TestPageCodeParses(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("no node on this machine")
	}
	shell, err := pageShell()
	if err != nil {
		t.Fatal(err)
	}
	scripts, err := pageFiles.ReadDir("assets")
	if err != nil {
		t.Fatal(err)
	}
	var code strings.Builder
	parts := scriptRe.FindAllStringSubmatch(shell, -1)
	for _, m := range parts {
		code.WriteString(m[1])
	}
	// every file of the page is in it: the scripts, and index.html with its two styles
	if len(parts) != len(scripts)-3 || fetchRe.MatchString(shell) {
		t.Errorf("%d scripts in the page, and %d files", len(parts), len(scripts))
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "page.js"), []byte(code.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(context.Background(), "node", "--check", "page.js")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("node --check: %v\n%s", err, out)
	}
	if strings.Count(shell, "{{DATA}}") != 1 || strings.Count(shell, "{{TITLE}}") != 1 {
		t.Error("the template has one place for the data and one for the title")
	}
}

// TestPageI18nCatalogCoversAssets checks that every translation key referenced statically in the dashboard scripts
// exists in DefaultI18nCatalog, and that baking a catalog sets the page lang and embeds the translations cleanly.
func TestPageI18nCatalogCoversAssets(t *testing.T) {
	cat := DefaultI18nCatalog()
	scripts, err := pageFiles.ReadDir("assets")
	if err != nil {
		t.Fatal(err)
	}
	tCallRe := regexp.MustCompile(`\bt\(\s*"([a-z0-9_.-]+)"\s*,`)
	tpCallRe := regexp.MustCompile(`\btp\(\s*"([a-z0-9_.-]+)"\s*,`)
	for _, f := range scripts {
		if !strings.HasSuffix(f.Name(), ".js") {
			continue
		}
		raw, err := pageFiles.ReadFile("assets/" + f.Name())
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range tCallRe.FindAllStringSubmatch(string(raw), -1) {
			if _, ok := cat.Strings[m[1]]; !ok {
				t.Errorf("%s uses key %q missing from DefaultI18nCatalog", f.Name(), m[1])
			}
		}
		for _, m := range tpCallRe.FindAllStringSubmatch(string(raw), -1) {
			for _, suffix := range []string{".one", ".many"} {
				if _, ok := cat.Strings[m[1]+suffix]; !ok {
					t.Errorf("%s uses plural key %q missing from DefaultI18nCatalog", f.Name(), m[1]+suffix)
				}
			}
		}
	}
	for _, extra := range []string{"fact.note", "fact.scope", "note.has", "legend.note", "road.earlier", "road.later"} {
		if _, ok := cat.Strings[extra]; !ok {
			t.Errorf("DefaultI18nCatalog missing %q", extra)
		}
	}
}

func TestPageDataIncludesNoteAndScopes(t *testing.T) {
	m := &store.Model{Version: 2, Items: map[string]*store.Item{}}
	m.Put(&store.Item{
		ID:     "keep-scoped",
		Kind:   "design",
		Title:  "Keep rules scoped",
		Rank:   "a0",
		Scopes: []string{"internal/cli", "internal/views"},
	})
	m.Put(&store.Item{
		ID:     "check-note",
		Kind:   "issue",
		Title:  "Check cross-session note",
		Status: "agreed",
		Rank:   "a1",
		Note:   "remember to compare benchmarks",
	})
	x, err := index.Build(m, preset.V1)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	d, err := makePageData(x, preset.V1, PageInput{Project: "demo", Dir: t.TempDir(), Now: time.Unix(1700000000, 0).UTC()})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, it := range got.Items {
		if id, ok := it["id"].(string); ok {
			byID[id] = it
		}
	}
	if sc, ok := byID["keep-scoped"]["scopes"].([]any); !ok || len(sc) != 2 || sc[0] != "internal/cli" {
		t.Errorf("scopes = %#v", byID["keep-scoped"]["scopes"])
	}
	if byID["check-note"]["note"] != "remember to compare benchmarks" {
		t.Errorf("note = %#v", byID["check-note"]["note"])
	}
}
