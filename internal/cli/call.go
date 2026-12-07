package cli

import (
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// call is one run of one command.
type call struct {
	*app
	name string
	args []string
	fs   *flag.FlagSet
	json bool
	dir  string
}

// stringList is a flag that may repeat and may hold several values with commas.
type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }

func (s *stringList) Set(v string) error {
	for part := range strings.SplitSeq(v, ",") {
		if part = strings.TrimSpace(part); part != "" {
			*s = append(*s, part)
		}
	}
	return nil
}

// flags makes the flag set of the command, with the flags every command takes.
func (c *call) flags() {
	c.fs = flag.NewFlagSet(c.name, flag.ContinueOnError)
	c.fs.SetOutput(io.Discard)
	c.fs.BoolVar(&c.json, "json", false, "print the result as JSON")
	c.fs.StringVar(&c.dir, "C", "", "start the search for project.pmo in this directory")
}

// parse reads the arguments with flags and positional words in any order.
func (c *call) parse() ([]string, error) {
	var pos []string
	args := c.args
	for len(args) > 0 {
		a := args[0]
		args = args[1:]
		if a == "--" {
			pos = append(pos, args...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			pos = append(pos, a)
			continue
		}
		rest, err := c.setFlag(a, args)
		if err != nil {
			return nil, err
		}
		args = rest
	}
	return pos, nil
}

// setFlag sets the flag that arg names and returns the arguments left.
func (c *call) setFlag(arg string, args []string) ([]string, error) {
	name, value, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
	f := c.fs.Lookup(name)
	if f == nil {
		return nil, usageErr("%s: unknown flag %s", c.name, arg)
	}
	if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
		if !hasValue {
			value = "true"
		}
	} else if !hasValue {
		if len(args) == 0 {
			return nil, usageErr("%s: flag %s needs a value", c.name, arg)
		}
		value, args = args[0], args[1:]
	}
	if err := c.fs.Set(name, value); err != nil {
		return nil, usageErr("%s: bad value for %s: %v", c.name, arg, err)
	}
	return args, nil
}

// need checks the number of positional arguments.
func (c *call) need(pos []string, lo, hi int, what string) error {
	if len(pos) < lo || (hi >= 0 && len(pos) > hi) {
		return usageErr("%s: expected %s", c.name, what)
	}
	return nil
}

func (c *call) startDir() string {
	if c.dir != "" {
		return c.dir
	}
	return c.workDir()
}

func (c *call) storePath() (string, error) {
	p, err := store.Find(c.startDir())
	if err != nil {
		return "", fail("%v", err)
	}
	return p, nil
}

// read loads the store and the index and calls fn.
func (c *call) read(fn func(path string, x *index.Index) error) error {
	path, err := c.storePath()
	if err != nil {
		return err
	}
	m, err := store.Load(path)
	if err != nil {
		return fail("%v", err)
	}
	x, err := index.Build(m, c.p)
	if err != nil {
		return err
	}
	defer x.Close()
	return fn(path, x)
}

// guard says whether a change is checked against the rules of the preset.
type guard int

const (
	guarded guard = iota
	unguarded
)

// mutate takes the lock, calls fn on the model, and refuses the change when it
// breaks a rule of the preset that the store did not break before. It returns
// the index of the new state, which the caller closes.
func (c *call) mutate(fn func(m *store.Model, x *index.Index) error) (*index.Index, error) {
	return c.mutateWith(fn, guarded)
}

func (c *call) mutateWith(fn func(m *store.Model, x *index.Index) error, g guard) (*index.Index, error) {
	path, err := c.storePath()
	if err != nil {
		return nil, err
	}
	var after *index.Index
	err = store.Update(path, func(m *store.Model) error {
		var err error
		after, err = c.applyChange(m, fn, g)
		return err
	}, func(*store.Model) error {
		return c.writeDocs(path, after) // the docs follow the store, under the same lock
	})
	var pe *store.ParseError
	if errors.As(err, &pe) || errors.Is(err, store.ErrVersion) || os.IsNotExist(err) {
		return nil, fail("%v", err)
	}
	if err != nil {
		if after != nil {
			after.Close()
		}
		return nil, err
	}
	return after, nil
}

// applyChange runs fn on the model and checks the result against the preset.
func (c *call) applyChange(m *store.Model, fn func(m *store.Model, x *index.Index) error, g guard) (*index.Index, error) {
	before, err := index.Build(m, c.p)
	if err != nil {
		return nil, err
	}
	defer before.Close()
	known, err := presetProblems(before)
	if err != nil {
		return nil, err
	}
	if err := fn(m, before); err != nil {
		return nil, err
	}
	after, err := index.Build(m, c.p)
	if err != nil {
		return nil, err
	}
	if g == guarded {
		return after, c.refuseNew(after, known)
	}
	return after, nil
}

func presetProblems(x *index.Index) (map[string]bool, error) {
	ps, err := x.Problems()
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, p := range ps {
		if p.Preset {
			known[p.Key()] = true
		}
	}
	return known, nil
}

// refuseNew fails when the change made a rule of the preset break that held before.
func (c *call) refuseNew(after *index.Index, known map[string]bool) error {
	ps, err := after.Problems()
	if err != nil {
		return err
	}
	var lines []string
	for _, p := range ps {
		if p.Preset && !known[p.Key()] {
			lines = append(lines, "refused: "+p.ID+": "+p.Message)
		}
	}
	if len(lines) > 0 {
		return fail("%s", strings.Join(lines, "\npmo: "))
	}
	return nil
}

// readBody reads the text that --body points at: "-" is stdin and "@file" is a file.
func (c *call) readBody(spec string) (string, error) {
	var data []byte
	var err error
	switch {
	case spec == "-":
		data, err = io.ReadAll(c.env.Stdin)
	case strings.HasPrefix(spec, "@") && len(spec) > 1:
		data, err = os.ReadFile(filepath.Clean(spec[1:]))
	default:
		return "", usageErr("--body takes - (stdin) or @<file>")
	}
	if err != nil {
		return "", fail("reading the body: %v", err)
	}
	return store.NormalizeBody(string(data)), nil
}

// resolveRefs checks every [[id]] in a body and writes it with the full ID.
func resolveRefs(x *index.Index, body string) (string, error) {
	var firstErr error
	out := store.MapRefs(body, func(ref string) string {
		id, err := x.Resolve(ref)
		if err != nil {
			if firstErr == nil {
				firstErr = fail("in the body, [[%s]]: %v", ref, err)
			}
			return "[[" + ref + "]]"
		}
		return "[[" + id + "]]"
	})
	return out, firstErr
}
