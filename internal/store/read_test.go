package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestAFileIsReadUpToTheLimitAndRefusedOneByteMore(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte("12345678"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := readCapped(path, 8); err != nil || string(got) != "12345678" {
		t.Fatalf("at the limit: %q, %v", got, err)
	}
	link := filepath.Join(filepath.Dir(path), "link")
	if err := os.Symlink(filepath.Base(path), link); err != nil {
		t.Fatal(err)
	}
	if got, err := readCapped(link, 8); err != nil || string(got) != "12345678" {
		t.Fatalf("through a link: %q, %v", got, err)
	}
	_, err := readCapped(path, 7)
	if te, ok := errors.AsType[*TooLargeError](err); !ok || te.Max != 7 {
		t.Fatalf("over the limit: %v", err)
	}
	if got, want := (&TooLargeError{Path: "p", Max: MaxFileBytes}).Error(), "p is larger than 256 MiB, the most that pmo reads of a store file"; got != want {
		t.Errorf("message %q, want %q", got, want)
	}
}

func TestALoadOfAFileOverTheLimitIsRefused(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), FileName)
	f, err := os.Create(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(MaxFileBytes + 1); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	for name, load := range map[string]func(string) (*Model, error){"Load": Load, "LoadForReading": LoadForReading} {
		if _, err := load(path); !errors.As(err, new(*TooLargeError)) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := Update(path, func(*Model) error { return nil }, nil); !errors.As(err, new(*TooLargeError)) {
		t.Errorf("Update: %v", err)
	}
	if _, err := Trial(path, func(*Model) error { return nil }, nil); !errors.As(err, new(*TooLargeError)) {
		t.Errorf("Trial: %v", err)
	}
}
