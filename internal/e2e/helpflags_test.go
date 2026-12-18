package e2e

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestSelectMustFollowTheCommand(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, args := range [][]string{
		{"--json", "--select", "store", "version"},
		{"--select=store", "version", "--json"},
		{"--select", "store", "version"},
	} {
		r := run(dir, "", pmoBin, args...)
		if r.code != 2 || !strings.Contains(r.err, "--select goes after the command") {
			t.Errorf("%v: %+v", args, r)
		}
	}
	if r := run(dir, "", pmoBin, "--select", "--help"); r.code != 0 || !strings.Contains(r.out, "usage: pmo") {
		t.Errorf("help: %+v", r)
	}
	if r := run(dir, "", pmoBin, "--json", "version", "--select", "pmo"); r.code != 0 || !strings.HasPrefix(r.out, `{"pmo":`) {
		t.Errorf("selection: %+v", r)
	}
}

// Help offers --no-ids on a command exactly when a run of that command takes it, in text and in JSON, on the reads
// and on the writes: an agent that picks its flags from help never learns a restriction by failing.
func TestHelpOffersNoIDsExactlyWhereARunTakesIt(t *testing.T) {
	skipIfPacked(t, "flag help and validation do not depend on packed store")
	t.Parallel()
	p := newProject(t)
	p.add("feature", "One")
	var help struct {
		Commands []struct {
			Name  string     `json:"name"`
			Flags []helpFlag `json:"flags"`
		} `json:"commands"`
	}
	if err := json.Unmarshal([]byte(p.pmoOK("help", "--json")), &help); err != nil {
		t.Fatal(err)
	}
	offered := 0
	for _, c := range help.Commands {
		inJSON := slices.ContainsFunc(c.Flags, func(f helpFlag) bool { return f.Name == "--no-ids" })
		inText := strings.Contains(p.pmoOK("help", c.Name), "--no-ids")
		r := p.pmo(c.Name, "--no-ids")
		refused := strings.Contains(r.err, "does not take --no-ids")
		if inJSON != inText || inJSON == refused {
			t.Errorf("%s: offered in JSON %v, in text %v, refused by a run %v\n%s", c.Name, inJSON, inText, refused, r.err)
		}
		if inJSON {
			offered++
		}
	}
	if offered == 0 || offered == len(help.Commands) {
		t.Errorf("%d of %d commands offer --no-ids", offered, len(help.Commands))
	}
}

// A key that a full list refuses is refused by an empty one too, so that a sample of empty output tells a caller the
// truth; a key that a row can have prints [] on an empty list.
func TestASelectOfAnEmptyListIsCheckedLikeAFullOne(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "One")
	p.add("checkpoint", "Empty")
	for _, args := range [][]string{{"list"}, {"list", "--from", "empty", "--follow", "delivers", "--depth", "1"}} {
		r := p.pmo(append(args, "--json", "--select", "links")...)
		if r.code != 2 || !strings.Contains(r.out+r.err, `no result has the key \"links\"`) {
			t.Errorf("%v: exit %d\n%s%s", args, r.code, r.out, r.err)
		}
	}
	if got := p.pmoOK("list", "--from", "empty", "--follow", "delivers", "--depth", "1", "--json", "--select", "status"); got != "[]\n" {
		t.Errorf("got %q", got)
	}
}
