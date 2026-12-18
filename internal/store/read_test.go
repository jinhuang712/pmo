package store

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/jinhuang712/pmo/internal/testutil"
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

func TestRegularReadersFollowSymlinks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path, link := filepath.Join(dir, "file"), filepath.Join(dir, "link")
	const body = "plain file\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Base(path), link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{path, link} {
		if data, err := ReadRegular(path); err != nil || string(data) != body {
			t.Errorf("ReadRegular(%s) = %q, %v", path, data, err)
		}
		f, err := OpenRegular(path)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(f)
		_ = f.Close()
		if err != nil || string(data) != body {
			t.Errorf("OpenRegular(%s) read %q, %v", path, data, err)
		}
	}
}

func TestRegularReadersPreserveMissingFileErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	missing, link := filepath.Join(dir, "missing"), filepath.Join(dir, "dangling")
	if err := os.Symlink(filepath.Base(missing), link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{missing, link} {
		_, openErr := OpenRegular(path)
		_, readErr := ReadRegular(path)
		for _, err := range []error{openErr, readErr} {
			if !os.IsNotExist(err) || !errors.Is(err, os.ErrNotExist) {
				t.Errorf("%s: want a missing file error, got %v", path, err)
			}
		}
	}
}

func TestRegularReadersRefuseDirectories(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if f, err := OpenRegular(dir); err == nil {
		_ = f.Close()
		t.Error("OpenRegular opened a directory")
	}
	if data, err := ReadRegular(dir); err == nil || data != nil {
		t.Errorf("ReadRegular read a directory: %q, %v", data, err)
	}
}

func TestReadersRefuseNamedPipesWithoutOpeningThem(t *testing.T) {
	t.Parallel()
	for _, reader := range []struct {
		name string
		read func(string) error
		want string
	}{
		{"OpenRegular", func(path string) error {
			f, err := OpenRegular(path)
			if f != nil {
				_ = f.Close()
			}
			return err
		}, "expected a regular file, found a named pipe"},
		{"ReadRegular", func(path string) error {
			_, err := ReadRegular(path)
			return err
		}, "expected a regular file, found a named pipe"},
		{"ReadCapped", func(path string) error {
			_, err := ReadCapped(path)
			return err
		}, "expected a store file, found a named pipe"},
	} {
		for _, via := range []string{"direct", "symlink"} {
			t.Run(reader.name+"/"+via, func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				pipe := filepath.Join(dir, "pipe")
				path := pipe
				if via == "symlink" {
					path = filepath.Join(dir, "link")
					if err := os.Symlink(filepath.Base(pipe), path); err != nil {
						t.Fatal(err)
					}
				}
				testutil.CheckPipeUnopened(t, pipe, func() {
					want := path + ": " + reader.want
					if err := reader.read(path); err == nil || err.Error() != want {
						t.Errorf("got %v, want %q", err, want)
					}
				})
			})
		}
	}
}
