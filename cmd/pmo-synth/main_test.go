package main

import (
	"os"
	"strings"
	"testing"
)

func TestSynthHelpAndExistingFile(t *testing.T) {
	t.Chdir(t.TempDir())
	for arg, want := range map[string]int{"-h": 0, "--help": 0, "--unknown": 2} {
		var out strings.Builder
		if got := run([]string{arg}, &out); got != want || !strings.Contains(out.String(), "usage: pmo-synth") {
			t.Errorf("%s exited %d with %q", arg, got, out.String())
		}
		if _, err := os.Stat(arg); !os.IsNotExist(err) {
			t.Fatalf("unexpected directory for %s: %v", arg, err)
		}
	}
	if err := os.WriteFile("project.pmo", []byte("existing"), fileMode); err != nil {
		t.Fatal(err)
	}
	if err := generate("."); !os.IsExist(err) {
		t.Fatalf("expected a refusal, got %v", err)
	}
	if data, err := os.ReadFile("project.pmo"); err != nil || string(data) != "existing" {
		t.Fatalf("changed existing file: %v", err)
	}
}
