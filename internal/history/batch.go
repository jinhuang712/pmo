package history

import (
	"bufio"
	"bytes"
	"cmp"
	"fmt"
	"io"
	"strconv"
	"strings"
)

func parseSizedVersion(v version, line string) (version, bool) {
	fields := strings.Fields(line)
	// In place of these three, git prints the name and "missing" for a missing store.
	if len(fields) != 3 || fields[1] != "blob" {
		return version{}, false
	}
	n, err := strconv.Atoi(fields[2])
	if err != nil {
		return version{}, false
	}
	v.object, v.size = fields[0], n
	return v, true
}

// sizedBlobs keeps the versions with a store blob and records their sizes.
func sizedBlobs(git Git, versions []version) ([]version, error) {
	if len(versions) == 0 {
		return nil, nil
	}
	cmd := git("cat-file", "--batch-check")
	cmd.Stdin = strings.NewReader(names(versions))
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(versions) {
		return nil, fmt.Errorf("git cat-file returned %d sizes for %d versions", len(lines), len(versions))
	}
	var existing []version
	sawGap := false
	for i, line := range lines {
		v, ok := parseSizedVersion(versions[i], line)
		if !ok {
			sawGap = true
			continue
		}
		if sawGap && len(existing) > 0 {
			existing[len(existing)-1].afterGap = true
		}
		sawGap = false
		existing = append(existing, v)
	}
	if sawGap && len(existing) > 0 {
		existing[len(existing)-1].afterGap = true
	}
	return existing, nil
}

func names(versions []version) string {
	var b strings.Builder
	for _, v := range versions {
		b.WriteString(cmp.Or(v.object, v.blob))
		b.WriteByte('\n')
	}
	return b.String()
}

// readAhead is how many versions git unpacks before they are asked for.
const readAhead = 4

// readAll reads every version through one git process and gives the bytes of each to fn, in their order. git goes on
// with the next versions while fn works on one.
func readAll(git Git, versions []version, fn func(version, []byte)) error {
	cmd := git("cat-file", "--batch")
	cmd.Stdin = strings.NewReader(names(versions))
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	blobs := make(chan []byte, readAhead)
	var failed error // set before blobs is closed, and read after
	go func() {
		defer close(blobs)
		in := bufio.NewReader(pipe)
		for _, v := range versions {
			data, err := readBlob(in, v.size)
			if err != nil {
				failed = err
				return
			}
			blobs <- data
		}
	}()
	next := 0
	for data := range blobs {
		fn(versions[next], data)
		next++
	}
	if failed != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return failed
	}
	return cmd.Wait()
}

// readBlob reads one answer of git cat-file: a line about the blob, its bytes, and the end of a line.
func readBlob(in *bufio.Reader, size int) ([]byte, error) {
	head, err := in.ReadString('\n')
	if err != nil {
		return nil, err
	}
	if !strings.HasSuffix(strings.TrimSpace(head), " "+strconv.Itoa(size)) {
		return nil, fmt.Errorf("git cat-file said %q", head)
	}
	data := make([]byte, size+1)
	if _, err := io.ReadFull(in, data); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(data, []byte("\n")), nil
}
