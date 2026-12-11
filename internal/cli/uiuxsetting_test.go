package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestUIUXFlagHelpAndEmptyPaths(t *testing.T) {
	var out, stderr bytes.Buffer
	env := Env{Dir: t.TempDir(), Stdout: &out, Stderr: &stderr}
	if code := Run([]string{"help", "uiux"}, env); code != ExitOK {
		t.Fatalf("help exit %d: %s", code, stderr.String())
	}
	for _, flag := range []string{"--base", "--no-base", "--prototype-dir", "--no-prototype-dir"} {
		if !strings.Contains(out.String(), flag) {
			t.Errorf("help lacks %s", flag)
		}
	}
	for _, flag := range []string{"--base=", "--no-base=", "--prototype-dir="} {
		stderr.Reset()
		if code := Run([]string{"uiux", flag}, env); code != ExitUsage || !strings.Contains(stderr.String(), "must not be empty") {
			t.Errorf("%s: exit %d, stderr %q", flag, code, stderr.String())
		}
	}
}
