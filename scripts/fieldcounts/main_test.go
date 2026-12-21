package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunEndToEnd(t *testing.T) {
	dir := t.TempDir()
	sessionsDir := filepath.Join(dir, "sessions", "2026", "01", "02")
	if err := os.MkdirAll(sessionsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	sessionPath := filepath.Join(sessionsDir, "rollout-made-for-the-test.jsonl")
	raw := strings.Join(syntheticSessionLines(t), "\n") + "\n"
	if err := os.WriteFile(sessionPath, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	idsPath := filepath.Join(dir, "ids.json")
	idsJSON := `[{"id":"a-b-c"},{"id":"onlyone-hyphenlong"},{"id":"` + testLeaked + `"}]`
	if err := os.WriteFile(idsPath, []byte(idsJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	err := run([]string{
		"--sessions", filepath.Join(dir, "sessions"),
		"--since", "2026-01-02 00:00",
		"--until", "2026-01-03 00:00",
		"--ids", idsPath,
		"--top", "1",
	}, time.UTC, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run failed: %v (stderr: %s)", err, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"sessions 1, with pmo 1; shell calls with pmo 4; calls of pmo 6",
		"       2  first-item",
		"replies to a person 2; with an ID of 1 looked for: 1; with a pmo command: 1",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout missing %q:\n%s", want, out)
		}
	}
	if _, err := parseOptions([]string{"--sessions", dir, "--since", "2026-01-02 00:00", "--until", "2026-01-03 00:00", "--top", "-1"}, time.UTC, &stderr); err == nil {
		t.Error("expected negative --top to fail")
	}
	if got, err := expandHome(`~\sessions`); err != nil || strings.HasPrefix(got, "~") {
		t.Errorf("expandHome windows tilde = (%q, %v)", got, err)
	}
}
