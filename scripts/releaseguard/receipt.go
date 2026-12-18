package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
)

const maxArchive = 3 << 20

// Only keep fields which identify the publication. Download counters and
// other mutable presentation fields must not affect a comparison.
type publication struct {
	ID         int64     `json:"id"`
	Tag        string    `json:"tag_name"`
	Draft      *bool     `json:"draft"`
	Prerelease *bool     `json:"prerelease"`
	Published  time.Time `json:"published_at"`
	Assets     []asset   `json:"assets"`
}

type asset struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
	Size  int64  `json:"size"`
}

// Read the full paginated listing, including drafts. A failed lookup must
// never be interpreted as permission to create a new release.
func lookup(input io.Reader, tag string) (*publication, error) {
	var pages [][]publication
	data, err := io.ReadAll(input)
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(data, &pages) != nil || len(pages) == 0 {
		return nil, errors.New("invalid release listing")
	}
	for _, page := range pages {
		if page == nil {
			return nil, errors.New("missing release page")
		}
	}
	return findPublication(slices.Concat(pages...), tag)
}

func findPublication(releases []publication, tag string) (*publication, error) {
	var match *publication
	for _, r := range releases {
		if r.ID <= 0 || r.Tag == "" {
			return nil, errors.New("unidentified release")
		}
		if r.Tag != tag {
			continue
		}
		if match != nil {
			return nil, fmt.Errorf("multiple releases for %s", tag)
		}
		match = &r
	}
	return match, nil
}

// Recompute the exact manifest before either an upload or a download.
// The expected digest comes from the build step, outside the asset set.
func archiveSizes(dir *os.Root, digest string) (map[string]int64, error) {
	var sums bytes.Buffer
	sizes := make(map[string]int64)
	for _, platform := range []string{"darwin_amd64", "darwin_arm64", "linux_amd64", "linux_arm64"} {
		name := "pmo_" + platform + ".tar.gz"
		data, err := dir.ReadFile(name)
		if err != nil {
			return nil, err
		}
		if len(data) == 0 || len(data) > maxArchive {
			return nil, fmt.Errorf("invalid archive size for %s: %d", name, len(data))
		}
		sizes[name] = int64(len(data))
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(data), name)
	}
	file, err := dir.ReadFile("checksums.txt")
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(sums.Bytes(), file) || fmt.Sprintf("%x", sha256.Sum256(file)) != digest {
		return nil, errors.New("assets differ from the reviewed build manifest")
	}
	sizes["checksums.txt"] = int64(len(file))
	return sizes, nil
}

func (r *publication) validate(sizes map[string]int64) error {
	if r.Draft == nil || *r.Draft || r.Prerelease == nil || *r.Prerelease || r.Published.IsZero() {
		return fmt.Errorf("release %d is not a completed publication", r.ID)
	}
	if len(r.Assets) != len(sizes) {
		return fmt.Errorf("release %d has %d assets, expected %d", r.ID, len(r.Assets), len(sizes))
	}
	seen := make(map[string]bool)
	for _, a := range r.Assets {
		if a.ID <= 0 || a.Size <= 0 || a.State != "uploaded" || a.Size != sizes[a.Name] || seen[a.Name] {
			return fmt.Errorf("incomplete or unexpected asset %q on release %d", a.Name, r.ID)
		}
		seen[a.Name] = true
	}
	return nil
}

func inspect(tag, digest string) error {
	if !releaseTag.MatchString(tag) {
		return errors.New("invalid tag")
	}
	dir, err := os.OpenRoot("dist")
	if err != nil {
		return err
	}
	sizes, err := archiveSizes(dir, digest)
	if err = errors.Join(err, dir.Close()); err != nil {
		return err
	}
	r, err := lookup(os.Stdin, tag)
	if err != nil {
		return err
	}
	if r == nil {
		fmt.Println("absent")
		return nil
	}
	if err := r.validate(sizes); err != nil {
		return err
	}
	slices.SortFunc(r.Assets, func(a, b asset) int { return strings.Compare(a.Name, b.Name) })
	return json.NewEncoder(os.Stdout).Encode(r)
}
