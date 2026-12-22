// Command fieldcounts counts how agents used pmo in a time window, from the session logs of Codex and Claude Code.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type stringList []string

func (s *stringList) String() string {
	return strings.Join(*s, ",")
}

func (s *stringList) Set(value string) error {
	*s = append(*s, value)
	return nil
}

type options struct {
	sessions stringList
	since    string
	until    string
	idFiles  stringList
	leaveOut stringList
	top      int
}

func parseOptions(args []string, loc *time.Location, stderr io.Writer) (options, error) {
	fsFlags := flag.NewFlagSet("fieldcounts", flag.ContinueOnError)
	fsFlags.SetOutput(stderr)

	var opt options
	opt.top = defaultTop
	var sinceStr, untilStr string
	fsFlags.Var(&opt.sessions, "sessions", "a folder of sessions of Codex or Claude Code; may repeat")
	fsFlags.StringVar(&sinceStr, "since", "", `"YYYY-MM-DD HH:MM", local time`)
	fsFlags.StringVar(&untilStr, "until", "", `"YYYY-MM-DD HH:MM", local time`)
	fsFlags.Var(&opt.idFiles, "ids", "output of pmo list --json --select id; may repeat")
	fsFlags.Var(&opt.leaveOut, "leave-out", "a folder whose work is not counted, such as the one where pmo is built; may repeat")
	fsFlags.IntVar(&opt.top, "top", defaultTop, "how many of the items read most to print")

	if err := fsFlags.Parse(args); err != nil {
		return options{}, err
	}
	if len(opt.sessions) == 0 || sinceStr == "" || untilStr == "" {
		return options{}, errors.New("--sessions, --since, and --until are required")
	}
	if opt.top < 0 {
		return options{}, errors.New("--top must be 0 or more")
	}
	var err error
	if opt.since, err = utcIn(sinceStr, loc); err != nil {
		return options{}, err
	}
	if opt.until, err = utcIn(untilStr, loc); err != nil {
		return options{}, err
	}
	return opt, nil
}

func expandHome(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") && !strings.HasPrefix(path, `~\`) {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if path == "~" {
		return home, nil
	}
	return filepath.Join(home, path[2:]), nil
}

func loadIDs(paths []string) ([]string, error) {
	seen := make(map[string]struct{})
	for _, rawPath := range paths {
		if err := loadIDFile(rawPath, seen); err != nil {
			return nil, err
		}
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids, nil
}

func loadIDFile(rawPath string, seen map[string]struct{}) error {
	expanded, err := expandHome(rawPath)
	if err != nil {
		return err
	}
	clean := filepath.Clean(expanded)
	dir, err := os.OpenRoot(filepath.Dir(clean))
	if err != nil {
		return err
	}
	data, readErr := dir.ReadFile(filepath.Base(clean))
	if err := errors.Join(readErr, dir.Close()); err != nil {
		return err
	}
	var rows []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return fmt.Errorf("parse %s: %w", rawPath, err)
	}
	filterLeakIDs(rows, seen)
	return nil
}

type sessionWalker struct {
	reader   *sessionReader
	ids      []string
	leaveOut []string
	tally    *tally
}

func walkSessions(opt options, ids []string) (*tally, error) {
	w := sessionWalker{reader: newSessionReader(opt.since, opt.until), ids: ids, tally: newTally()}
	for _, folder := range opt.leaveOut {
		expanded, err := expandHome(folder)
		if err != nil {
			return nil, err
		}
		w.leaveOut = append(w.leaveOut, filepath.Clean(expanded))
	}
	for _, folder := range opt.sessions {
		if err := w.walk(folder); err != nil {
			return nil, err
		}
	}
	return w.tally, nil
}

func (w *sessionWalker) walk(folder string) error {
	expanded, err := expandHome(folder)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Clean(expanded))
	if err != nil {
		return err
	}
	walkErr := fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".jsonl") {
			return err
		}
		// A file that was last written before the window holds nothing of it.
		if info, err := d.Info(); err != nil || info.ModTime().UTC().Format(utcEventTimeLayout) < w.reader.since {
			return err
		}
		return w.process(root, path)
	})
	return errors.Join(walkErr, root.Close())
}

// leaves says whether a session began in a folder that is left out, or under it.
func (w *sessionWalker) leaves(folder string) bool {
	return slices.ContainsFunc(w.leaveOut, func(out string) bool {
		return folder == out || strings.HasPrefix(folder, out+string(filepath.Separator))
	})
}

func (w *sessionWalker) process(root *os.Root, path string) error {
	f, err := root.Open(path)
	if err != nil {
		return err
	}
	got, readErr := w.reader.read(f)
	if err := errors.Join(readErr, f.Close()); err != nil {
		return err
	}
	if w.leaves(got.folder) {
		return nil
	}
	if got.anyEvent {
		w.tally.sessions++
	}
	countSession(w.tally, filepath.Base(path), got.calls, got.replies, w.ids)
	if got.context.ofPMO.most > 0 {
		w.tally.contexts = append(w.tally.contexts, got.context)
	}
	return nil
}

func run(args []string, loc *time.Location, stdout, stderr io.Writer) error {
	opt, err := parseOptions(args, loc, stderr)
	if err != nil {
		return err
	}
	ids, err := loadIDs(opt.idFiles)
	if err != nil {
		return err
	}
	t, err := walkSessions(opt, ids)
	if err != nil {
		return err
	}
	_, err = io.WriteString(stdout, formatReport(t, len(ids), opt.top))
	return err
}

func main() {
	if err := run(os.Args[1:], time.Local, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "fieldcounts:", err)
		os.Exit(1)
	}
}
