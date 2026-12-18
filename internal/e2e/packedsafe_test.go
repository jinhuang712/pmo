package e2e

import (
	"encoding/binary"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jinhuang712/pmo/internal/synth"
)

// packedHeader is the size of the header of a packed file: the magic, the format, the lengths of the base and of the
// changes, and a checksum.
const packedHeader = 17

// baseOf returns the bytes of the base of a packed file, and the length of its changes.
func baseOf(t *testing.T, data string) (string, int) {
	t.Helper()
	if len(data) < packedHeader {
		t.Fatalf("a packed file of %d bytes", len(data))
	}
	baseLen := int(binary.LittleEndian.Uint32([]byte(data[5:9])))
	changesLen := int(binary.LittleEndian.Uint32([]byte(data[9:13])))
	return data[packedHeader : packedHeader+baseLen], changesLen
}

// The ordinary commands write the changes over the base, and leave the bytes of the base as they are.
func TestOrdinaryCommandsKeepTheBytesOfTheBase(t *testing.T) {
	t.Parallel()
	fx := packedFixture(t)
	base, _ := baseOf(t, fx.read("project.pmo"))
	for _, args := range [][]string{
		{"add", "task", "A new task", "--id", "new-task"},
		{"set", fx.f2, "title=A new title", "summary=and a summary"},
		{"move", fx.f11, "--in", fx.f2},
		{"link", "new-task", "blocks", fx.f2},
		{"tag", fx.f2, "later"},
		{"rename", "new-task", "renamed-task"},
		{"rm", "renamed-task"},
	} {
		fx.pmoOK(args...)
		got, changes := baseOf(t, fx.read("project.pmo"))
		if got != base {
			t.Fatalf("pmo %v wrote a new base", args)
		}
		if changes == 0 {
			t.Errorf("pmo %v left no changes over the base", args)
		}
	}
}

// A damaged file is refused by every command, and the error names the part that is damaged; check says the same.
func TestADamagedPackedFileIsRefused(t *testing.T) {
	t.Parallel()
	fx := packedFixture(t)
	cli := fx.inProcess()
	good := fx.read("project.pmo")
	baseLen := len(good) - packedHeader
	if _, changes := baseOf(t, good); changes > 0 {
		baseLen -= changes
	}
	for _, c := range []struct {
		name string
		bad  string
		part string
	}{
		{"a byte of the header", flipAt(good, 6), "pack: header:"},
		{"a byte of the base", flipAt(good, packedHeader+baseLen/2), "pack: "},
		{"the last byte", flipAt(good, len(good)-1), "pack: "},
		{"cut short", good[:len(good)/2], "pack: header: the file has"},
	} {
		fx.write("project.pmo", c.bad)
		check := func(p *project, args ...string) {
			t.Helper()
			r := p.pmo(args...)
			cause := "project.pmo: " + c.part
			if r.code != 1 || !strings.Contains(r.err, cause) || !failedOnly(r.out, cause) {
				t.Errorf("%s: pmo %v: exit %d, stdout %q, stderr %q", c.name, args, r.code, r.out, r.err)
			}
			if fx.read("project.pmo") != c.bad {
				t.Fatalf("%s: pmo %v changed the damaged file", c.name, args)
			}
		}
		// Exercise process exit and both output streams on a read and a write.
		check(fx.project, "list")
		check(fx.project, "set", fx.f2, "title=Never")
		check(cli, "show", fx.f2)
		check(cli, "summary")
		check(cli, "find", "context")
		check(cli, "tree")
		check(cli, "text")
		check(cli, "add", "task", "Never")
		check(cli, "render")
		check(cli, "dashboard")
		check(cli, "upgrade")
		check(cli, "check")
	}
	fx.write("project.pmo", good)
	fx.pmoOK("check")
}

func flipAt(s string, i int) string {
	b := []byte(s)
	b[i] ^= 0xff
	return string(b)
}

// A write that is killed part way leaves the store as it was, or as the write made it, and never between.
func TestAWriteCutShortLeavesTheOldFile(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "already exercises packed stores directly")
	p := packedCopy(t, synth.Store(synth.Spec{Modules: 2, Docs: 120, Items: 2500, BodyBytes: 1300}))
	start := time.Now()
	p.pmoOK("set", "doc-0007", "title=Timed")
	whole := time.Since(start) // the kills are spread over one and a half times a whole write
	cut, landed, left := 0, 0, 0
	const runs = 40
	for i := range runs {
		before := p.read("project.pmo")
		title := fmt.Sprintf("Title %d", i)
		c := startPmo(p.dir, "set", "doc-0007", "title="+title)
		time.Sleep(whole * 3 / 2 * time.Duration(i) / runs)
		_ = c.cmd.Process.Signal(syscall.SIGKILL)
		r := c.wait()
		after := p.read("project.pmo")
		switch {
		case after == before:
			cut++
		case strings.Contains(p.pmoOK("show", "doc-0007"), title):
			landed++
		default:
			t.Fatalf("run %d (exit %d): the store is neither the old one nor the new one", i, r.code)
		}
		left += len(tempFiles(t, p.dir)) // before the check, which writes nothing and so removes nothing
		if r := p.pmo("check"); r.code == 1 {
			t.Fatalf("run %d: check: %s", i, r.err)
		}
	}
	t.Logf("%d writes cut short, %d landed", cut, landed)
	if cut == 0 || landed == 0 {
		t.Errorf("%d writes cut short and %d landed: the test must see both", cut, landed)
	}
	t.Logf("a temporary file lay there after %d of the %d runs", left, runs)
	p.pmoOK("set", "doc-0007", "title=Last")
	if still := tempFiles(t, p.dir); len(still) > 0 {
		t.Errorf("the write after the killed ones left their temporary files: %v", still)
	}
}

// tempFiles lists the temporary files of pmo under a folder.
func tempFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.Contains(d.Name(), ".tmp-") {
			out = append(out, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Writers at once on a packed store wait for each other, and every change lands.
func TestTwoWritersAtOnceOnAPackedStore(t *testing.T) {
	t.Parallel()
	fx := packedFixture(t)
	before := strings.Count(fx.pmoOK("list"), "\n")
	var cmds []*cmdRun
	for i := range 10 {
		cmds = append(cmds, startPmo(fx.dir, "add", "task", "At once "+strings.Repeat("x", i)))
		cmds = append(cmds, startPmo(fx.dir, "set", fx.f2, fmt.Sprintf("summary=writer %d", i)))
	}
	for _, c := range cmds {
		if r := c.wait(); r.code != 0 {
			t.Fatalf("a writer failed: exit %d %s", r.code, r.err)
		}
	}
	if n := strings.Count(fx.pmoOK("list"), "\n"); n != before+10 {
		t.Errorf("%d items, want %d", n, before+10)
	}
	if !fx.isPacked() {
		t.Error("the store is no longer packed")
	}
	if got := fx.pmoOK("check"); got != "" {
		t.Errorf("check: %q", got)
	}
}
