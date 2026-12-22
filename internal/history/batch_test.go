package history

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// answering is a git that answers every batch with the same bytes.
func answering(t *testing.T, answer string) Git {
	t.Helper()
	file := filepath.Join(t.TempDir(), "answer")
	if err := os.WriteFile(file, []byte(answer), 0o600); err != nil {
		t.Fatal(err)
	}
	return func(...string) *exec.Cmd {
		return exec.CommandContext(t.Context(), "cat", file) //nolint:gosec // a file of this test
	}
}

func TestReadAllGivesEveryVersionInItsOrder(t *testing.T) {
	t.Parallel()
	var answer strings.Builder
	var versions []version
	want := ""
	for text := range strings.FieldsSeq("one two three four five six seven eight nine ten") {
		answer.WriteString("0123 blob " + strconv.Itoa(len(text)) + "\n" + text + "\n")
		versions = append(versions, version{blob: text, size: len(text)})
		want += text + "=" + text + " "
	}
	got := ""
	err := readAll(answering(t, answer.String()), versions, func(v version, data []byte) { got += v.blob + "=" + string(data) + " " })
	if err != nil || got != want {
		t.Errorf("read %q, %v; want %q", got, err, want)
	}
}

// What git gave before it failed is passed on, and the failure is said.
func TestReadAllStopsWhereGitFails(t *testing.T) {
	t.Parallel()
	for name, rest := range map[string]string{
		"missing":   "0123 missing\n",
		"cut short": "0123 blob 5\nth",
		"no answer": "",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			versions := []version{{blob: "a", size: 3}, {blob: "b", size: 5}, {blob: "c", size: 1}}
			var got []string
			err := readAll(answering(t, "0123 blob 3\none\n"+rest), versions, func(v version, data []byte) { got = append(got, v.blob+"="+string(data)) })
			if err == nil || len(got) != 1 || got[0] != "a=one" {
				t.Errorf("read %v, %v; want the first version and an error", got, err)
			}
		})
	}
}

func TestSizedBlobsNamesTheBytesAndMarksTheGaps(t *testing.T) {
	t.Parallel()
	versions := []version{{blob: "c4:store"}, {blob: "c3:store"}, {blob: "c2:store"}, {blob: "c1:store"}}
	got, err := sizedBlobs(answering(t, "aaaa blob 10\nc3:store missing\nbbbb tree 7\ncccc blob 12\n"), versions)
	if err != nil || len(got) != 2 {
		t.Fatalf("sized %+v, %v; want the first and the last", got, err)
	}
	if got[0].object != "aaaa" || got[0].size != 10 || !got[0].afterGap {
		t.Errorf("newest = %+v, want aaaa of 10 bytes after a gap", got[0])
	}
	if got[1].object != "cccc" || got[1].size != 12 || got[1].afterGap {
		t.Errorf("oldest = %+v, want cccc of 12 bytes", got[1])
	}
	if n := names(got); n != "aaaa\ncccc\n" {
		t.Errorf("asks git for %q, want the names of the bytes", n)
	}
}
