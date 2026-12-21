package scripts_test

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const fakeCIGo = `#!/bin/sh
case "$GOFLAGS" in *-run*) exit 1 ;; esac
case "$1" in
	list)
		printf '%s\n' example/core example/internal/pack example/internal/e2e
		;;
	build)
		;;
	vet)
		echo "vet $*" >> calls
		;;
	test)
		case "$*" in
			*"-list ."*)
				echo "list $*" >> calls
				printf '%s\n' TestDelta TestAlpha TestCharlie TestBeta TestEcho
				if [ "${FAKE_EXTRA_ENTRY:-}" != "" ]; then
					printf '%s\n' "$FAKE_EXTRA_ENTRY"
				fi
				printf 'ok  \texample/internal/e2e\t0.010s\n'
				;;
			*)
				if [ -n "$PMO_TEST_BIN" ]; then exit 1; fi
				echo "${PMO_E2E_PACKED:-0} $*" >> calls
				;;
		esac
		;;
esac
`

func runCICheck(t *testing.T, extraEnv []string, args ...string) (string, error) {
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
	script, err := os.ReadFile("ci-check.sh")
	if err != nil {
		t.Fatal(err)
	}
	write := func(path, data string) {
		t.Helper()
		if err := dir.WriteFile(path, []byte(data), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write("scripts/ci-check.sh", string(script))
	write("bin/go", fakeCIGo)
	write("bin/gofmt", "#!/bin/sh\n")
	write("bin/pmo", "#!/bin/sh\necho \"pmo $*\" >> calls\n")
	cmd := exec.CommandContext(t.Context(), "/bin/bash", "scripts/ci-check.sh")
	cmd.Args = append(cmd.Args, args...)
	cmd.Dir = dir.Name()
	cmd.Env = append([]string{
		"PATH=" + dir.Name() + "/bin:/usr/bin:/bin",
		"PMO_E2E_PACKED=1",
		"PMO_TEST_BIN=other",
		"GOFLAGS=-run=Nothing",
	}, extraEnv...)
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	calls, readErr := dir.ReadFile("calls")
	if readErr != nil && !os.IsNotExist(readErr) {
		t.Fatal(readErr)
	}
	return string(calls), err
}

var ciSliceCases = []struct {
	name string
	args []string
	want string
}{
	{
		name: "core full",
		args: []string{"core", "full"},
		want: "0 test -count=1 example/core example/internal/pack\nvet vet ./...\npmo check\npmo render --check\n",
	},
	{
		name: "core checkpoint",
		args: []string{"core", "checkpoint"},
		want: "0 test -count=1 -short example/core example/internal/pack\nvet vet ./...\npmo check\npmo render --check\n",
	},
	{
		name: "e2e packed full",
		args: []string{"e2e-packed", "full"},
		want: "1 test -count=1 ./internal/e2e/\n",
	},
	{
		name: "e2e packed checkpoint",
		args: []string{"e2e-packed", "checkpoint"},
		want: "1 test -count=1 -short ./internal/e2e/\n",
	},
	{
		name: "race core",
		args: []string{"race-core"},
		want: "0 test -count=1 -race -shuffle=on example/core\n",
	},
	{
		name: "race pack",
		args: []string{"race-pack"},
		want: "0 test -count=1 -race -shuffle=on ./internal/pack\n",
	},
}

func TestCISlicesCoverAllChecks(t *testing.T) {
	t.Parallel()
	for _, tc := range ciSliceCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			calls, err := runCICheck(t, nil, tc.args...)
			if err != nil {
				t.Fatalf("%v: %v", tc.args, err)
			}
			if calls != tc.want {
				t.Errorf("calls = %q, want %q", calls, tc.want)
			}
		})
	}
}

func TestCIShardPartitionIsCompleteAndDisjoint(t *testing.T) {
	t.Parallel()
	var seen []string
	for _, spec := range []string{"1/3", "2/3", "3/3"} {
		calls, err := runCICheck(t, nil, "e2e", spec, "full")
		if err != nil {
			t.Fatalf("e2e %s: %v", spec, err)
		}
		seen = append(seen, extractShardTests(t, calls)...)
	}
	slices.Sort(seen)
	want := []string{"TestAlpha", "TestBeta", "TestCharlie", "TestDelta", "TestEcho"}
	if !slices.Equal(seen, want) {
		t.Fatalf("union of shards = %v, want %v", seen, want)
	}
	calls, err := runCICheck(t, nil, "race-e2e", "1/2")
	if err != nil {
		t.Fatalf("race-e2e: %v", err)
	}
	if !strings.Contains(calls, "list test -race -list . ./internal/e2e\n") ||
		!strings.Contains(calls, "0 test -count=1 -race -shuffle=on -run ^(TestAlpha|TestCharlie|TestEcho)$ ./internal/e2e/\n") {
		t.Fatalf("unexpected race-e2e calls:\n%s", calls)
	}
	packedCalls, err := runCICheck(t, nil, "e2e-packed", "2/2", "full")
	if err != nil {
		t.Fatalf("e2e-packed 2/2: %v", err)
	}
	if !strings.Contains(packedCalls, "1 test -count=1 -run ^(TestBeta|TestDelta)$ ./internal/e2e/\n") {
		t.Fatalf("unexpected e2e-packed shard calls:\n%s", packedCalls)
	}
}

func TestCIShardRejectsBadInputAndUnexpectedEntries(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"e2e", "0/3"},
		{"e2e", "4/3"},
		{"e2e", "bad"},
		{"e2e", "6/6"},
		{"race-e2e", "2/1"},
	} {
		if _, err := runCICheck(t, nil, args...); err == nil {
			t.Errorf("expected %v to fail", args)
		}
	}
	if _, err := runCICheck(t, []string{"FAKE_EXTRA_ENTRY=FuzzStore"}, "e2e", "1/2", "full"); err == nil {
		t.Error("expected unexpected non-Test entry to fail sharding")
	}
}

func extractShardTests(t *testing.T, calls string) []string {
	t.Helper()
	_, rest, ok := strings.Cut(calls, "-run ^(")
	if !ok {
		t.Fatalf("missing -run pattern in:\n%s", calls)
	}
	pattern, _, ok := strings.Cut(rest, ")$")
	if !ok || pattern == "" {
		t.Fatalf("unterminated -run pattern in:\n%s", calls)
	}
	return strings.Split(pattern, "|")
}
