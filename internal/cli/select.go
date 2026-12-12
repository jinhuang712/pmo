package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"io"
	"slices"
	"strings"
)

// checkSelect refuses --select where it cannot work: without --json, or with no field.
func (c *call) checkSelect() error {
	c.fs.Visit(func(f *flag.Flag) {
		if f.Name == "select" {
			c.selectSet = true
		}
	})
	if !c.selectSet {
		return nil
	}
	if !c.json {
		return usageErr("%s: --select works only with --json", c.name)
	}
	if len(c.selected) == 0 {
		return usageErr("%s: --select needs at least one field", c.name)
	}
	return nil
}

// printJSON writes one JSON value, cut down to the keys that --select names.
func (c *call) printJSON(v any) error {
	if !c.selectSet {
		return c.app.printJSON(v)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	out, err := selectKeys(b, c.selected)
	if err != nil {
		return err
	}
	_, err = c.env.Stdout.Write(append(out, '\n'))
	return err
}

// object is a JSON object that keeps the order of its keys.
type object struct {
	keys []string
	vals map[string]json.RawMessage
}

// readObject reads raw as a JSON object, and says false when it is another value.
func readObject(raw []byte) (*object, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, false
	}
	o := &object{vals: map[string]json.RawMessage{}}
	for dec.More() {
		k, err := dec.Token()
		if err != nil {
			return nil, false
		}
		key, _ := k.(string)
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, false
		}
		o.keys = append(o.keys, key)
		o.vals[key] = val
	}
	return o, true
}

// selection is a JSON value as a list of parts, and which of the parts are objects.
type selection struct {
	elems  []json.RawMessage
	objs   []*object
	single bool
	// have lists the keys of the objects, each once, in the order they are first seen.
	have []string
}

// readSelection reads raw as an object or as an array. It says false for any other value.
func readSelection(raw []byte) (*selection, bool) {
	s := &selection{}
	if _, ok := readObject(raw); ok {
		s.single = true
		s.elems = []json.RawMessage{raw}
	} else if err := json.Unmarshal(raw, &s.elems); err != nil {
		return nil, false
	}
	s.objs = make([]*object, len(s.elems))
	found := map[string]bool{}
	for i, e := range s.elems {
		o, ok := readObject(e)
		if !ok {
			continue
		}
		s.objs[i] = o
		for _, k := range o.keys {
			if !found[k] {
				found[k] = true
				s.have = append(s.have, k)
			}
		}
	}
	return s, true
}

// selectKeys keeps the named keys of a JSON object, or of each object in a JSON array, in the order they are named.
// A value that holds no object is given back as it is.
func selectKeys(raw []byte, fields []string) ([]byte, error) {
	s, ok := readSelection(raw)
	if !ok || len(s.have) == 0 {
		return raw, nil
	}
	for _, f := range fields {
		if !slices.Contains(s.have, f) {
			return nil, usageErr("--select: no result has the key %q; the keys are %s", f, strings.Join(s.have, ", "))
		}
	}
	return s.write(fields), nil
}

func (s *selection) write(fields []string) []byte {
	var out bytes.Buffer
	if !s.single {
		out.WriteByte('[')
	}
	for i, e := range s.elems {
		if i > 0 {
			out.WriteByte(',')
		}
		if s.objs[i] == nil {
			out.Write(e)
			continue
		}
		writeSelected(&out, s.objs[i], fields)
	}
	if !s.single {
		out.WriteByte(']')
	}
	return out.Bytes()
}

func writeSelected(w io.Writer, o *object, fields []string) {
	_, _ = io.WriteString(w, "{")
	first := true
	for _, f := range fields {
		val, ok := o.vals[f]
		if !ok {
			continue
		}
		if !first {
			_, _ = io.WriteString(w, ",")
		}
		first = false
		k, _ := json.Marshal(f)
		_, _ = w.Write(k)
		_, _ = io.WriteString(w, ":")
		_, _ = w.Write(val)
	}
	_, _ = io.WriteString(w, "}")
}
