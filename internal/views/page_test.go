package views

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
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
	assets, err := pageFiles.ReadDir("assets")
	if err != nil {
		t.Fatal(err)
	}
	var code strings.Builder
	parts := scriptRe.FindAllStringSubmatch(shell, -1)
	for _, m := range parts {
		code.WriteString(m[1])
	}
	scripts := 0
	for _, asset := range assets {
		if strings.HasSuffix(asset.Name(), ".js") {
			scripts++
		}
	}
	// The shell includes every asset, except the template itself.
	if len(parts) != scripts || len(parts)+strings.Count(shell, "<style>") != len(assets)-1 || fetchRe.MatchString(shell) {
		t.Errorf("%d scripts and %d styles in the page, and %d assets", len(parts), strings.Count(shell, "<style>"), len(assets))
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

func TestPageDataCarriesUIUXSettingsAndLinks(t *testing.T) {
	m := store.New()
	m.Version = store.FormatVersion
	m.AddSetting(store.DesignBaseSetting, "guide.md")
	m.AddSetting(store.DesignBaseSetting, "tokens.css")
	m.AddSetting(store.PrototypeDirSetting, "shots")
	home := &store.Item{ID: "home", Kind: "screen", Files: []string{"shots/home.html"}}
	story := &store.Item{ID: "story", Kind: "story"}
	home.SetFileRole("shots/home.html", "prototype")
	goTo := store.Link{Type: "leads-to", Target: "settings"}
	covers := store.Link{Type: "covers", Target: "home"}
	home.AddLink(goTo)
	home.SetLinkValue(goTo, store.TriggerKey, "open-settings")
	story.AddLink(covers)
	story.SetLinkValue(covers, store.StepKey, "a1")
	m.Put(home)
	m.Put(story)
	m.Put(&store.Item{ID: "settings", Kind: "screen"})
	x, err := index.Build(m, preset.V1)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	dir := t.TempDir()
	got, err := makePageData(x, preset.V1, PageInput{Dir: dir, OutDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if got.BaseHref != "" {
		t.Errorf("same-dir baseHref = %q, want empty", got.BaseHref)
	}
	if !slices.Equal(got.DesignBase, []string{"guide.md", "tokens.css"}) || got.PrototypeDir != "shots" {
		t.Errorf("UI/UX settings are %v and %q", got.DesignBase, got.PrototypeDir)
	}
	byID := map[string]pageItem{}
	for _, it := range got.Items {
		byID[it.ID] = it
	}
	if want := []pageEdge{{Type: "leads-to", Target: "settings", Trigger: "open-settings"}}; !slices.Equal(byID["home"].Links, want) {
		t.Errorf("home links = %+v, want %+v", byID["home"].Links, want)
	}
	if want := []pageEdge{{Type: "covers", Target: "home", Step: "a1"}}; !slices.Equal(byID["story"].Links, want) {
		t.Errorf("story links = %+v, want %+v", byID["story"].Links, want)
	}
	if want := []pageFile{{Name: "home.html", Path: "shots/home.html", Role: "prototype", HTML: true, Size: "missing"}}; !slices.Equal(byID["home"].Files, want) {
		t.Errorf("home files = %+v, want %+v", byID["home"].Files, want)
	}
}

func TestPageBaseHrefHandlesNestedOutDir(t *testing.T) {
	dir := t.TempDir()
	if got := pageBaseHref(dir, dir); got != "" {
		t.Errorf("same-dir baseHref = %q, want empty", got)
	}
	if got := pageBaseHref(dir, dir+"/docs/preview"); got != "../../" {
		t.Errorf("nested-out baseHref = %q, want ../../", got)
	}
}
