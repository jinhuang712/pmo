package engine

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestALimitReadsUpToItsSizeAndRefusesOneByteMore(t *testing.T) {
	l := Limit{Bytes: 8, Of: "a test"}
	if got, err := l.ReadAll(strings.NewReader("12345678"), "stdin"); err != nil || string(got) != "12345678" {
		t.Fatalf("at the limit: %q, %v", got, err)
	}
	_, err := l.ReadAll(strings.NewReader("123456789"), "stdin")
	if err == nil || err.Error() != "stdin is larger than 8 bytes, the most that pmo reads of a test" {
		t.Fatalf("over the limit: %v", err)
	}
	if f := Describe(err); f.Code != CodeUsage {
		t.Errorf("code %q, want %q", f.Code, CodeUsage)
	}
}

func TestALimitNeverPullsMoreThanOneByteAfterItsSize(t *testing.T) {
	r := &countingReader{}
	_, err := Limit{Bytes: 1000, Of: "a test"}.ReadAll(r, "endless")
	if err == nil {
		t.Fatal("an endless source was read to its end")
	}
	if r.n > 1001 {
		t.Errorf("read %d bytes of an endless source for a limit of 1000", r.n)
	}
}

type countingReader struct{ n int }

func (c *countingReader) Read(p []byte) (int, error) {
	c.n += len(p)
	return len(p), nil
}

func TestReadFileTakesAFileFromAnywhereAndSaysWhichFileIsTooLarge(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "big.md")
	if err := os.WriteFile(big, []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	l := Limit{Bytes: 10, Of: "a test"}
	if got, err := l.ReadFile(big, "big.md"); err != nil || len(got) != 10 {
		t.Fatalf("at the limit: %d, %v", len(got), err)
	}
	_, err := Limit{Bytes: 9, Of: "a test"}.ReadFile(big, "big.md")
	if err == nil || !strings.HasPrefix(err.Error(), "big.md is larger than 9 bytes") {
		t.Errorf("over the limit: %v", err)
	}
	_, err = l.ReadFile(filepath.Join(dir, "none.md"), "none.md")
	if err == nil || !strings.HasPrefix(err.Error(), "reading none.md: ") || Describe(err).Code != CodeFailed {
		t.Errorf("a file that is not there: %v", err)
	}
}

func TestSettleSaysALineThatIsTooLongAsTheFailureOfTheLimit(t *testing.T) {
	l := Limit{Bytes: 1 << 20, Of: "a test"}
	err := l.Settle(bufio.ErrTooLong, "the lines", bufio.ErrTooLong)
	if err == nil || Describe(err).Code != CodeUsage {
		t.Errorf("a long line: %v", err)
	}
	if err := l.CheckSize(1<<20, "f"); err != nil {
		t.Errorf("at the limit: %v", err)
	}
	if err := l.CheckSize(1<<20+1, "f"); err == nil || !strings.Contains(err.Error(), "1 MiB") {
		t.Errorf("over the limit: %v", err)
	}
}
