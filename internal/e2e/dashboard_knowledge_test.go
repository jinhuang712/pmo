package e2e

import (
	"strings"
	"testing"
)

func TestProjectKnowledgeAcrossLevels(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add module Reports --id reports --path reports
add module Help --id help --path help
add feature Export --in reports --id export --scope src/export/month --note "Local reminder"
add task Dates --in export --id dates
add feature Guide --in help --id guide --scope src/exporter
add design "Keep dates" --id keep --scope src/export
add design "Show preview" --id preview --in reports
add design Steps --id steps --in help
add decision Format --id format --in reports
add decision Names --id names
add decision Schedule --id schedule --in help
add decision Previous --id old
add issue Feedback --id feedback
link format shapes export
link format shapes keep
link format relates feedback
link format replaces old
link names shapes export
link schedule shapes guide
`, "batch")
	p.pmoInOK("**Premise.** Early trial\nwith [[feedback]].\n\nKeep the date column.", "set", "format", "--body", "-")
	p.pmoInOK("**Premise.** Superseded.", "set", "old", "--body", "-")
	p.pmoInOK("Mentions **Premise.** only.\n\n> **Premise.** Quote\n\n~~~\n**Premise.** Code\n~~~\n\n- **Premise.** List\n\n**Premise.**", "set", "names", "--body", "-")
	p.pmoOK("upgrade")
	p.write("labels.json", `{"lang":"zh-CN","strings":{"why.premise":"假设","why.with_premises":"含假设的决策","link.rules":"适用规则"}}`)
	p.pmoOK("dashboard", "--i18n", "labels.json")
	wantAll(t, p.pmoOK("show", "dates"), "shapes export", "scope src/export", "module reports")
	guide := p.pmoOK("show", "guide", "--json")
	if strings.Contains(guide, "Keep dates") {
		t.Fatal("a similar path matched a different scope")
	}
	checkProjectPage(t, p, "knowledge")
	p.pmoOK("edit", "format", "--old", "Early trial", "--new", "Later trial")
	checkProjectPage(t, p, "revised")
	p.pmoOK("set", "export", "status=verified", "proof=Checked")
	checkProjectPage(t, p, "revised")
}

func TestPremiseWithoutModules(t *testing.T) {
	t.Parallel()
	browserMatrix(t)
	p := newProject(t)
	p.pmoOK("add", "decision", "Format", "--id", "format")
	p.pmoInOK("**Premise.** First\n\n**Premise.** Second", "set", "format", "--body", "-")
	p.pmoOK("dashboard")
	checkProjectPage(t, p, "flat")
}
