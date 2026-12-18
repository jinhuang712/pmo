package scripts_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

const fakeGo = `#!/bin/sh
case "$GOFLAGS" in *-run*) exit 1 ;; esac
case "$1" in
	list) printf '%s\n' example/core example/internal/e2e ;;
	test)
		[ "$PMO_E2E_BUILD" = "$PWD/bin/pmo" ] && [ -z "$PMO_TEST_BIN" ] || exit 1
		echo "${PMO_E2E_PACKED:-0} $*" >> calls
		case "$*" in
			*TestParent*)
				echo '    --- SKIP: TestParent/child (0.00s)'
				echo '--- PASS: TestParent (0.00s)' ;;
		esac
		case "$*" in *TestRead*) echo '--- PASS: TestRead (0.00s)' ;; esac
		case "$*" in
			*TestTextOnly*)
				result=PASS
				if [ "${PMO_E2E_PACKED:-0}" = 1 ]; then result=SKIP; fi
				echo "--- $result: TestTextOnly (0.00s)" ;;
		esac ;;
esac
`

// Run the real dispatcher with stand-ins so testing it never starts another suite.
func runChecks(t *testing.T, args ...string) (string, error) {
	t.Helper()
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dir.Close() }()
	for _, sub := range []string{"bin", "scripts"} {
		if err := dir.Mkdir(sub, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	script, err := os.ReadFile("check.sh")
	if err != nil {
		t.Fatal(err)
	}
	write := func(path, data string) {
		t.Helper()
		if err := dir.WriteFile(path, []byte(data), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write("scripts/check.sh", string(script))
	write("bin/go", fakeGo)
	write("bin/gofmt", "#!/bin/sh\n")
	write("bin/pmo", "#!/bin/sh\n")
	cmd := exec.CommandContext(t.Context(), "/bin/bash", "scripts/check.sh")
	cmd.Args = append(cmd.Args, args...)
	cmd.Dir = dir.Name()
	cmd.Env = []string{"PATH=" + dir.Name() + "/bin:/usr/bin:/bin", "PMO_E2E_PACKED=1", "PMO_TEST_BIN=other", "GOFLAGS=-run=Nothing"}
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	calls, readErr := dir.ReadFile("calls")
	if readErr != nil {
		t.Fatal(readErr)
	}
	return string(calls), err
}

func TestCheckLevels(t *testing.T) {
	for _, mode := range []string{"dev", "checkpoint", "full", "release"} {
		calls, err := runChecks(t, mode)
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if mode == "dev" {
			if calls != "0 test -short example/core\n" {
				t.Errorf("development: %s", calls)
			}
			continue
		}
		want := "0 test -count=1 ./...\n1 test -count=1 ./internal/e2e/\n"
		if mode == "checkpoint" {
			want = strings.ReplaceAll(want, "-count=1", "-count=1 -short")
		}
		if mode == "release" {
			want += "0 test -count=1 -race -shuffle=on ./...\n"
		}
		if calls != want {
			t.Errorf("%s: %s", mode, calls)
		}
	}
}

func TestFocusedChecksRequireEveryNamedTest(t *testing.T) {
	calls, err := runChecks(t, "dev", "--both", "TestRead")
	if err != nil || strings.Count(calls, "./internal/e2e") != 2 || !strings.Contains(calls, "1 test ") {
		t.Fatalf("both formats: %v, %s", err, calls)
	}
	if _, err := runChecks(t, "dev", "TestRead", "TestMissing"); err == nil {
		t.Error("accepted a missing test alongside a passing one")
	}
	if _, err := runChecks(t, "dev", "TestParent"); err == nil {
		t.Error("accepted a skipped child under a passing parent")
	}
	calls, err = runChecks(t, "dev", "--both", "TestRead", "TestTextOnly")
	if err == nil || !strings.Contains(calls, "1 test ") {
		t.Errorf("expected a skip in the packed run to fail: %v, %s", err, calls)
	}
}
