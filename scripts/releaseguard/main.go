package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/cli"
	"github.com/jinhuang712/pmo/internal/engine"
	"github.com/jinhuang712/pmo/internal/views"
)

const privateReport = 0o600

var releaseTag = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func versions(tag string) error {
	if !releaseTag.MatchString(tag) || tag != "v"+cli.Version {
		return fmt.Errorf("tag %q does not match the compiled version %s", tag, cli.Version)
	}
	for _, folder := range []string{".claude-plugin", ".antigravity-plugin"} {
		path := filepath.Join(folder, "plugin.json")
		data, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return err
		}
		var manifest struct{ Version string }
		if err := json.Unmarshal(data, &manifest); err != nil || "v"+manifest.Version != tag {
			return fmt.Errorf("%s does not match %s", path, tag)
		}
	}
	return nil
}

// Use exactly the delivery assessment that backs pmo check --delivery.
func readDelivery(e *engine.Engine, tag string, dir *os.Root) (views.Readiness, error) {
	reports, err := e.Delivery([]string{strings.ReplaceAll(tag, ".", "-")})
	if err != nil {
		return views.Readiness{}, err
	}
	data, err := json.Marshal(reports[0])
	if err != nil {
		return views.Readiness{}, err
	}
	return reports[0], dir.WriteFile("delivery.json", append(data, '\n'), privateReport)
}

func (a assessment) writeReview(dir *os.Root) error {
	data, err := json.MarshalIndent(a.application, "", "  ")
	if err != nil {
		return err
	}
	if err := dir.WriteFile("review.json", append(data, '\n'), privateReport); err != nil {
		return err
	}
	for _, text := range a.direct {
		fmt.Println("release: open:", text)
	}
	fmt.Printf("release: %d further conditions in related work\n", a.downstream)
	names := make([]string, 0, len(a.application.Coverage))
	for name := range a.application.Coverage {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		fmt.Printf("release: added after acceptance: %s on %d targets\n", name, len(a.application.Coverage[name].Targets))
	}
	fmt.Printf("release: full paths and review template: %s\n", dir.Name())
	return nil
}

func run(args []string) error {
	if len(args) == 3 && args[0] == "inspect" {
		return inspect(args[1], args[2])
	}
	if len(args) != 3 || !slices.Contains([]string{"rehearse", "check"}, args[0]) {
		return errors.New("use scripts/release-preflight.sh to run the checks first")
	}
	mode, tag, commit := args[0], args[1], args[2]
	if err := versions(tag); err != nil {
		return err
	}
	path, err := os.MkdirTemp("", "pmo-review.")
	if err != nil {
		return err
	}
	dir, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	return errors.Join(review(mode, tag, commit, dir), dir.Close())
}

func review(mode, tag, commit string, dir *os.Root) error {
	e := engine.New(engine.Options{Version: cli.Version})
	report, err := readDelivery(e, tag, dir)
	if err != nil {
		return err
	}
	a, err := assess(tag, commit, report, mode)
	if err != nil {
		return err
	}
	if err := a.checkDefects(e, report.Delivery.Items[0]); err != nil {
		return err
	}
	if err := a.writeReview(dir); err != nil {
		return err
	}
	if mode == "rehearse" {
		if a.clear() {
			fmt.Println("release: no outstanding delivery conditions reported")
		} else {
			fmt.Println("release: delivery conditions remain open for", tag)
		}
		return nil
	}
	return a.checkApproval([]byte(os.Getenv("PMO_RELEASE_APPROVAL")))
}

// An earlier review cannot cover bugs filed outside the delivery graph since then.
func (a *assessment) checkDefects(e *engine.Engine, root views.DeliveryItem) error {
	review := func(c views.Condition) bool { return c.Type == views.GapTaskset && c.ID == "clear-known-defects" }
	if !slices.ContainsFunc(root.Conditions, review) {
		if root.ID != "v0-2-0" && root.ID != "v0-2-1" {
			return nil
		}
		a.direct = append(a.direct, "missing defect review on this release")
	}
	bugs, err := e.List(engine.ListRequest{Kinds: []string{"bug"}})
	if err != nil {
		return err
	}
	for _, bug := range bugs {
		switch {
		case !e.Preset().IsClosed(bug.Status):
			a.direct = append(a.direct, "open bug "+bug.ID+" "+bug.Title)
		case bug.Status == e.Preset().DoneStatus && strings.TrimSpace(bug.Proof) == "":
			a.direct = append(a.direct, "bug without proof "+bug.ID+" "+bug.Title)
		}
	}
	return nil
}

func (a assessment) checkApproval(raw []byte) error {
	var approved approval
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if !json.Valid(raw) || decoder.Decode(&approved) != nil {
		return errors.New("missing or invalid PMO_RELEASE_APPROVAL")
	}
	return a.authorize(approved)
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
}
