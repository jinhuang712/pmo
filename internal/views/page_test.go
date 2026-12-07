package views_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/views"
)

var scriptRe = regexp.MustCompile(`(?s)<script>(.*?)</script>`)

// TestPageCodeParses checks that the code of the page is JavaScript, when node is on the machine.
func TestPageCodeParses(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("no node on this machine")
	}
	m := scriptRe.FindStringSubmatch(views.PageTemplate())
	if m == nil {
		t.Fatal("the template has no script")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "page.js"), []byte(m[1]), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(context.Background(), "node", "--check", "page.js")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("node --check: %v\n%s", err, out)
	}
	if strings.Count(views.PageTemplate(), "{{DATA}}") != 1 || strings.Count(views.PageTemplate(), "{{TITLE}}") != 1 {
		t.Error("the template has one place for the data and one for the title")
	}
}
