package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

// The line for the store follows its form: a packed store gets the binary line in place of the text one, and a text
// store keeps a binary line that is there.
func TestAttrLineFollowsTheForm(t *testing.T) {
	dir := t.TempDir()
	attrs := filepath.Join(dir, ".gitattributes")
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string {
		data, err := os.ReadFile(filepath.Clean(attrs))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	write(store.FileName, "pmo 1\n")
	write(".gitattributes", "*.png binary\n")
	if done, err := wireAttrLine(dir); err != nil || len(done) != 1 || read() != "*.png binary\n"+attrLine+"\n" {
		t.Fatalf("text: %v %v\n%s", done, err, read())
	}
	m := store.New()
	m.Pack()
	data, err := m.File()
	if err != nil {
		t.Fatal(err)
	}
	write(store.FileName, string(data))
	if done, err := wireAttrLine(dir); err != nil || len(done) != 1 || read() != "*.png binary\n"+packedAttrLine+"\n" {
		t.Fatalf("packed: %v %v\n%s", done, err, read())
	}
	if done, err := wireAttrLine(dir); err != nil || len(done) != 0 {
		t.Fatalf("again: %v %v", done, err)
	}
	write(store.FileName, "pmo 2\n")
	if done, err := wireAttrLine(dir); err != nil || len(done) != 0 || read() != "*.png binary\n"+packedAttrLine+"\n" {
		t.Fatalf("a text store keeps the packed line: %v %v\n%s", done, err, read())
	}
}
