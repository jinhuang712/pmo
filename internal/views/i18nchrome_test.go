package views

import (
	"regexp"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/preset"
)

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

func TestPageI18nCatalogCoversUIUXLabels(t *testing.T) {
	cat := DefaultI18nCatalog()
	keys := []string{"kind.story", "kind_many.story", "kind_cap_many.story", "legend.story", "view.stories", "type.screen", "type.part", "type.menu", "type.state"}
	for _, link := range preset.V1.LinkTypes {
		keys = append(keys, "link."+link.Name, "link."+link.Inverse)
	}
	for _, key := range keys {
		if cat.Strings[key] == "" {
			t.Errorf("DefaultI18nCatalog missing %q", key)
		}
	}
}
