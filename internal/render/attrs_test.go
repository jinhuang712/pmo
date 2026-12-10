package render

import (
	"strings"
	"testing"
)

func TestPatternRoundTrip(t *testing.T) {
	cases := map[string]string{
		"FEATURES.md":           "FEATURES.md",
		"docs/app/NOTES.md":     "docs/app/NOTES.md",
		"my docs/Notes.md":      `"my docs/Notes.md"`,
		"star*.md":              `star\*.md`,
		"q[1].md":               `q\[1].md`,
		`say "hi"/x.md`:         `"say \"hi\"/x.md"`,
		"#top.md":               `\#top.md`,
		"my docs/a*b.md":        `"my docs/a\\*b.md"`,
		"tab\tname.md":          `"tab\tname.md"`,
		"unicode/文档.md":         "unicode/文档.md",
		"back\\slash/with s.md": `"back\\\\slash/with s.md"`,
	}
	for path, want := range cases {
		if got := Pattern(path); got != want {
			t.Errorf("Pattern(%q) = %q, want %q", path, got, want)
		}
		if back := Unpattern(Pattern(path)); back != path {
			t.Errorf("Unpattern(Pattern(%q)) = %q", path, back)
		}
	}
}

func TestApplyBlock(t *testing.T) {
	docs := []string{"ROADMAP.md", "FEATURES.md", "my docs/Notes.md", "docs/app/FEATURES.md"}
	block := BlockBegin + "\nFEATURES.md merge=pmo-doc\nROADMAP.md merge=pmo-doc\ndocs/app/FEATURES.md merge=pmo-doc\n\"my docs/Notes.md\" merge=pmo-doc\n" + BlockEnd + "\n"
	// created in a file that has other lines, which are not touched
	got := string(ApplyBlock([]byte("*.pmo merge=pmo\n*.png binary\n"), docs))
	if got != "*.pmo merge=pmo\n*.png binary\n"+block {
		t.Fatalf("created:\n%s", got)
	}
	// stable
	if again := string(ApplyBlock([]byte(got), docs)); again != got {
		t.Fatalf("not stable:\n%s", again)
	}
	// updated in place: lines after the block stay after it
	withTail := strings.Replace(got, BlockEnd+"\n", BlockEnd+"\n*.txt text\n", 1)
	upd := string(ApplyBlock([]byte(withTail), []string{"FEATURES.md"}))
	want := "*.pmo merge=pmo\n*.png binary\n" + BlockBegin + "\nFEATURES.md merge=pmo-doc\n" + BlockEnd + "\n*.txt text\n"
	if upd != want {
		t.Fatalf("updated:\n%s\nwant:\n%s", upd, want)
	}
	// no doc: no block, and the other lines stay
	if none := string(ApplyBlock([]byte(upd), nil)); none != "*.pmo merge=pmo\n*.png binary\n*.txt text\n" {
		t.Fatalf("removed:\n%s", none)
	}
	if ApplyBlock(nil, nil) != nil {
		t.Error("nothing in, nothing out")
	}
	// the old per-doc lines of round 2 move into the block
	old := "*.pmo merge=pmo\nFEATURES.md merge=pmo-doc\nROADMAP.md merge=pmo-doc\n*.png binary\n"
	if mig := string(ApplyBlock([]byte(old), []string{"FEATURES.md", "ROADMAP.md"})); mig !=
		"*.pmo merge=pmo\n*.png binary\n"+BlockBegin+"\nFEATURES.md merge=pmo-doc\nROADMAP.md merge=pmo-doc\n"+BlockEnd+"\n" {
		t.Fatalf("migrated:\n%s", mig)
	}
	if names := BlockDocs([]byte(got)); strings.Join(names, "|") != "FEATURES.md|ROADMAP.md|docs/app/FEATURES.md|my docs/Notes.md" {
		t.Errorf("BlockDocs: %v", names)
	}
	if names := BlockDocs([]byte(old)); strings.Join(names, "|") != "FEATURES.md|ROADMAP.md" {
		t.Errorf("BlockDocs of old lines: %v", names)
	}
}

func TestMergeBlockDocsAndStripBlock(t *testing.T) {
	base := []string{"FEATURES.md", "DESIGNS.md"}
	ours := []string{"GOALS.md", "DESIGNS.md"}
	theirs := []string{"FEATURES.md", "ROADMAP.md", "DESIGNS.md"}
	got := MergeBlockDocs(base, ours, theirs)
	if strings.Join(got, "|") != "DESIGNS.md|GOALS.md|ROADMAP.md" {
		t.Fatalf("MergeBlockDocs: %v", got)
	}
	withBlock := ApplyBlock([]byte("*.pmo merge=pmo\n"), got)
	if stripped := string(StripBlock(withBlock)); stripped != "*.pmo merge=pmo\n" {
		t.Errorf("StripBlock: %q", stripped)
	}
}
