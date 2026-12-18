package testutil

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// CheckPipeUnopened checks that read does not open the pipe, even when a writer is waiting.
func CheckPipeUnopened(t *testing.T, path string, read func()) {
	t.Helper()
	const (
		pipeMode       = 0o600
		writerTimeout  = 5 * time.Second
		writerSchedule = 25 * time.Millisecond
	)
	path = filepath.Clean(path)
	if err := syscall.Mkfifo(path, pipeMode); err != nil {
		t.Fatal(err)
	}
	started, done := make(chan struct{}), make(chan struct{})
	var writerErr error
	go func() {
		close(started)
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		writerErr = err
		if err == nil {
			_ = f.Close()
		}
		close(done)
	}()
	t.Cleanup(func() {
		// Release the writer even when the check fails.
		f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = f.Close() }()
		select {
		case <-done:
			if writerErr != nil {
				t.Error(writerErr)
			}
		case <-time.After(writerTimeout):
			t.Error("could not release the waiting pipe writer")
		}
	})

	<-started
	// Give the writer time to enter open before running the reader.
	time.Sleep(writerSchedule)
	read()
	select {
	case <-done:
		t.Errorf("the waiting pipe writer opened: %v", writerErr)
	case <-time.After(writerSchedule):
	}
}
