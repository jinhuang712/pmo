package e2e

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The fake service advances on calls. Record the requested wait between
// queries so the test can check the retry order without a wall clock.
const fakeReleaseDelay = `#!/bin/sh
echo "wait $*" >> "$SERVICE/events"
`

// Run the workflow's final Bash block with real packages, a local Git
// remote and the actual installer.
const fakeReleaseService = `#!/bin/bash
set -eu
cd "$SERVICE"
case "$1 $2" in
"api --paginate")
	[[ $3 == --slurp ]]
	echo query >> events
	if [[ $FAULT == unavailable ]]; then exit 1; fi
	if [[ $FAULT == "no receipt" && -f published ]]; then exit 1; fi
	if [[ $FAULT == delayed && -f published && ! -f waited ]]; then
		touch waited
		echo '[[]]'
		exit 0
	fi
	if [[ -f published ]]; then cat published; else echo '[[]]'; fi ;;
"release create")
	echo create >> events
	[[ $3 == "$GITHUB_REF_NAME" && $9 == --verify-tag && ! -f published ]]
	if [[ $FAULT == interrupted ]]; then exit 1; fi
	cp listing published
	mkdir assets
	for f in "${@:4:5}"; do cp "$CHECKOUT/$f" assets/; done
	if [[ $FAULT == partial ]]; then
		rm assets/pmo_linux_arm64.tar.gz
		sed 's/"uploaded"/"starter"/g' listing > published
		exit 1
	fi
	if [[ $FAULT == changed ]]; then printf X | dd of=assets/pmo_linux_arm64.tar.gz conv=notrunc 2>/dev/null; fi
	if [[ $FAULT == lost || $FAULT == delayed ]]; then exit 1; fi ;;
"release download")
	[[ $3 == "$GITHUB_REF_NAME" && $4 == --dir ]]
	echo download >> events
	cp assets/* "$5/"
	if [[ $FAULT == replaced ]]; then sed 's/"id":42/"id":43/g' listing > published; fi ;;
*) exit 99 ;;
esac
`

type receiptTrial struct {
	fault         string
	first, second bool
	creates       int
}

func exercisePublication(t *testing.T, p *project, head, change string) {
	t.Helper()
	root, releases := builtRelease(t)
	if err := os.Rename(filepath.Join(releases, releaseVersion), filepath.Join(p.dir, "dist")); err != nil {
		t.Fatal(err)
	}
	source := project{t: t, dir: root}
	workflow := source.read(".github/workflows/release.yml")
	_, block, ok := strings.Cut(workflow, "      - name: Reconcile or publish\n")
	if !ok {
		t.Fatal("missing publication step")
	}
	_, block, ok = strings.Cut(block, "        run: |\n")
	if !ok || strings.Contains(block, "${{") {
		t.Fatal("expected a literal publication step")
	}
	p.git("remote", "add", "origin", p.dir)
	refs := p.git("show-ref")
	cases := []receiptTrial{{"intact", true, true, 1}}
	if change == "approved" {
		cases = append(cases,
			receiptTrial{"lost", true, true, 1},
			receiptTrial{"no receipt", false, true, 1},
			receiptTrial{"delayed", true, true, 1},
			receiptTrial{"interrupted", false, true, 2},
			receiptTrial{"partial", false, false, 1},
			receiptTrial{"changed", false, false, 1},
			receiptTrial{"unavailable", false, false, 0},
			receiptTrial{"draft", false, false, 0},
			receiptTrial{"replaced", false, true, 1},
			receiptTrial{"manifest", false, false, 0},
			receiptTrial{"wrong target", false, false, 0},
			receiptTrial{"moved tag", false, false, 0},
		)
	}
	for _, tc := range cases {
		t.Run(tc.fault, func(t *testing.T) {
			// The moved-tag case switches origin and restores it before
			// the read-only trials start. Each service owns its own files.
			if tc.fault != "moved tag" {
				t.Parallel()
			}
			checkout := &project{t: t, dir: p.dir}
			testReceipt(t, checkout, block, head, tc)
			if checkout.git("show-ref") != refs || checkout.git("status", "--porcelain") != "" {
				t.Fatal("attempt changed input")
			}
		})
	}
}

func fakeService(t *testing.T, p *project) *project {
	t.Helper()
	s := &project{t: t, dir: t.TempDir()}
	entries, err := os.ReadDir(filepath.Join(p.dir, "dist"))
	if err != nil {
		t.Fatal(err)
	}
	var assets []map[string]any
	for i, entry := range entries {
		stat, err := entry.Info()
		if err != nil {
			t.Fatal(err)
		}
		assets = append(assets, map[string]any{"name": entry.Name(), "state": "uploaded", "id": i + 1, "size": stat.Size()})
	}
	data, err := json.Marshal(assets)
	if err != nil {
		t.Fatal(err)
	}
	s.write("listing", fmt.Sprintf(`[[{"id":1,"tag_name":"v1.2.3"}],[{"id":42,"tag_name":%q,"draft":false,"prerelease":false,"published_at":"2026-12-16T00:00:00Z","assets":%s}]]`, approvedTag, data))
	s.write("events", "")
	return s
}

func receiptInputs(t *testing.T, p, s *project, head, fault string) (string, string) {
	t.Helper()
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(p.read("dist/checksums.txt"))))
	switch fault {
	case "manifest":
		digest = strings.Repeat("0", 64)
	case "wrong target":
		head = strings.Repeat("0", 40)
	case "moved tag":
		remote := t.TempDir()
		p.git("clone", "--bare", "--no-hardlinks", p.dir, remote)
		p.git("-C", remote, "tag", "-f", approvedTag, "HEAD~")
		p.git("remote", "set-url", "origin", remote)
		t.Cleanup(func() { p.git("remote", "set-url", "origin", p.dir) })
	case "draft":
		s.write("published", strings.Replace(s.read("listing"), `"draft":false`, `"draft":true`, 1))
	}
	return head, digest
}

func testReceipt(t *testing.T, p *project, block, head string, tc receiptTrial) {
	t.Helper()
	s := fakeService(t, p)
	head, digest := receiptInputs(t, p, s, head, tc.fault)
	for attempt, pass := range []bool{tc.first, tc.second} {
		fault := tc.fault
		if attempt == 1 && fault != "unavailable" {
			fault = ""
		}
		s.write("receipt", "")
		env := []string{
			"SERVICE=" + s.dir, "CHECKOUT=" + p.dir, "FAULT=" + fault,
			"PATH=" + p.dir + "/service:/usr/bin:/bin", "GIT_ALLOW_PROTOCOL=file", "GH_TOKEN=", "GITHUB_TOKEN=",
			"GIT_OPTIONAL_LOCKS=0",
			"GITHUB_REF_NAME=" + approvedTag, "GITHUB_REPOSITORY=local/pmo", "GITHUB_STEP_SUMMARY=" + s.dir + "/receipt",
			fmt.Sprintf("GITHUB_RUN_ATTEMPT=%d", attempt+1),
			"PMO_REVIEWED_COMMIT=" + head, "PMO_BUILD_DIGEST=" + digest,
		}
		r := runEnv(p.dir, env, "bash", "-eo", "pipefail", "-c", `[[ $(command -v gh) == "$CHECKOUT/service/gh" ]] || exit 99
`+block)
		receipt := s.read("receipt")
		events := s.read("events")
		t.Logf("attempt=%d exit=%d calls so far=%q receipt=%t", attempt+1, r.code, strings.Fields(events), receipt != "")
		if (r.code == 0) != pass || (receipt != "") != pass {
			t.Fatalf("unexpected outcome: %+v receipt %s", r, receipt)
		}
		if !pass {
			wantAll(t, r.err, "Inspect the existing release before retrying.")
			t.Log(strings.TrimSpace(r.err))
		}
		if pass {
			outcome := "Confirmed publication after this attempt."
			if attempt == 1 && tc.fault != "interrupted" {
				outcome = "Reconciled an existing release without uploading."
			}
			wantAll(t, receipt, head, approvedTag, digest, "pmo "+releaseVersion, "pmo_linux_arm64.tar.gz", `"published_at"`, outcome, "Final release verification remains pending.")
		}
		if attempt == 0 && tc.fault == "lost" {
			wantAll(t, r.out, "Publisher did not confirm")
		}
	}
	events := s.read("events")
	if strings.Count(events, "create\n") != tc.creates || strings.HasPrefix(events, "create") {
		t.Fatalf("unsafe retry: %q", events)
	}
	checkReceiptDelays(t, tc.fault, events)
}

func checkReceiptDelays(t *testing.T, fault, events string) {
	t.Helper()
	var want string
	switch fault {
	case "delayed":
		want = "create\nquery\nwait 1\nquery\ndownload\n"
	case "interrupted":
		want = "create\nquery\nwait 1\nquery\nquery\nwait 1\nquery\ncreate\n"
	}
	if !strings.Contains(events, want) || strings.Count(events, "wait ") != strings.Count(want, "wait ") {
		t.Fatalf("unexpected retry delay for %s: %q", fault, events)
	}
}
