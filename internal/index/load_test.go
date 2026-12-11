package index

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

func TestUIUXRowsAndEdges(t *testing.T) {
	m := store.New()
	m.Version = store.FormatVersion
	m.AddSetting(store.DesignBaseSetting, "base.html")
	m.Put(&store.Item{ID: "story", Kind: "story", Rank: "a"})
	m.Put(&store.Item{ID: "home", Kind: "screen", Rank: "a", Files: []string{"home.html"}})
	m.Items["home"].SetFileRole("home.html", "prototype")
	l := store.Link{Type: "covers", Target: "home"}
	m.Items["story"].AddLink(l)
	m.Items["story"].SetLinkValue(l, store.StepKey, "a9")
	x, err := Build(m, preset.V1)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	bases := x.DesignBases()
	bases[0] = "changed"
	if got := x.DesignBases()[0]; got != "base.html" {
		t.Errorf("design bases share state: %s", got)
	}
	row, _, _ := x.Get("home")
	row.FileRoles["home.html"] = "built"
	row, _, _ = x.Get("home")
	if row.FileRoles["home.html"] != "prototype" {
		t.Errorf("rows share roles: %v", row.FileRoles)
	}
	out, err := x.LinksOut("story")
	if err != nil || len(out) != 1 || out[0].Step != "a9" {
		t.Errorf("outgoing coverage = %+v, %v", out, err)
	}
	in, err := x.LinksIn("home")
	if err != nil || len(in) != 1 || in[0].Step != "a9" {
		t.Errorf("incoming coverage = %+v, %v", in, err)
	}
}
