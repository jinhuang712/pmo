package cli

import (
	"bytes"
	"cmp"
	"encoding/json"
	"flag"
	"io"
	"reflect"
	"slices"
	"strings"
)

// takesSelect follows the result shapes declared in help. Help itself is outside the command list.
func takesSelect(name string) bool {
	cmd, ok := lookup(name)
	return !ok || len(cmd.keys) != 0
}

// checkSelect rejects a selection that cannot work before the command can change any files.
func (c *call) checkSelect() error {
	c.fs.Visit(func(f *flag.Flag) {
		if f.Name == "select" {
			c.selectSet = true
		}
	})
	if !c.selectSet {
		return nil
	}
	if !c.json && c.name != "show" && !c.textKeys() {
		return usageErr("%s: --select works only with --json, or with show, list or tree in text", c.name)
	}
	if len(c.selected) == 0 {
		return usageErr("%s: --select needs at least one field", c.name)
	}
	if !takesSelect(c.name) {
		return usageErr("%s: --select cannot select %q because the result has no fields", c.name, c.selected[0])
	}
	if !c.json && c.textKeys() {
		return c.checkTextKeys()
	}
	return nil
}

// printJSON writes one JSON value, cut down to the keys that --select names.
func (c *call) printJSON(v any) error {
	return c.printJSONKnown(v, jsonKeys(reflect.TypeOf(v)))
}

// printJSONKnown writes one JSON value, cut down to the keys that --select names; known lists the keys that a value
// of its kind can have, which --select may name though this value lacks them.
func (c *call) printJSONKnown(v any, known []string) error {
	return c.printJSONNested(v, known, "")
}

// printJSONNested writes one JSON value as printJSONKnown does, and cuts the objects under the key nest the same way,
// at every depth, such as the children of a tree.
func (c *call) printJSONNested(v any, known []string, nest string) error {
	return c.printJSONFields(v, c.selected, known, nest)
}

// printRowsJSON writes rows of a list or a tree as printJSONNested does, and keeps the ID of each row beside the keys
// that --select names, since a row is known by its ID.
func (c *call) printRowsJSON(v any, known []string, nest string) error {
	return c.printJSONFields(v, rowFields(c.selected), known, nest)
}

// rowFields gives the keys that --select names for a row, with its ID first when they leave it out.
func rowFields(selected []string) []string {
	if slices.Contains(selected, "id") {
		return selected
	}
	return append([]string{"id"}, selected...)
}

// printJSONFields writes one JSON value, cut down to fields when --select is given, and the objects under the key
// nest the same way at every depth.
func (c *call) printJSONFields(v any, fields, known []string, nest string) error {
	out, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if c.selectSet {
		if out, err = selectNested(out, fields, known, nest); err != nil {
			return err
		}
	}
	return c.writeJSONBytes(out)
}

// writeJSONBytes writes JSON that is cut already, on a line of its own, and counts the references it holds.
func (c *call) writeJSONBytes(out []byte) error {
	c.markJSON(out)
	_, err := c.env.Stdout.Write(append(out, '\n'))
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
// A value that holds no object is given back as it is. A key is known when an object of the result has it, or when
// known names it: the keys that an object of the result's type can have, such as a proof that this item lacks. An
// empty result of a type whose keys are known is checked against them too, so that a key that fails on a full list
// fails on an empty one.
func selectKeys(raw []byte, fields, known []string) ([]byte, error) {
	return selectNested(raw, fields, known, "")
}

// selectNested keeps the named keys as selectKeys does, and in the value of the key nest, when it is named, keeps
// them again at every depth.
func selectNested(raw []byte, fields, known []string, nest string) ([]byte, error) {
	s, ok := readSelection(raw)
	if !ok || len(s.have) == 0 {
		if ok && len(known) > 0 {
			if err := checkKnown(fields, nil, known); err != nil {
				return nil, err
			}
		}
		return raw, nil
	}
	if err := checkKnown(fields, s.have, known); err != nil {
		return nil, err
	}
	return s.write(fields, known, nest)
}

// checkKnown refuses a named key that no object of the result has and that its type cannot have either: a typo.
func checkKnown(fields, have, known []string) error {
	for _, f := range fields {
		if !slices.Contains(have, f) && !slices.Contains(known, f) {
			keys := slices.Clone(have)
			for _, k := range known {
				if !slices.Contains(keys, k) {
					keys = append(keys, k)
				}
			}
			return usageErr("--select: no result has the key %q; the keys are %s", f, strings.Join(keys, ", "))
		}
	}
	return nil
}

// jsonKeys gives the keys that encoding/json writes for a struct, or for the elements of a slice of structs, through
// pointers and embedded structs. A type that writes itself, or that is no struct, gives none.
func jsonKeys(t reflect.Type) []string {
	t = structOf(t)
	if t == nil {
		return nil
	}
	var keys []string
	for f := range t.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		switch {
		case name == "-" || !f.IsExported() && !f.Anonymous:
		case f.Anonymous && name == "":
			keys = append(keys, jsonKeys(f.Type)...)
		default:
			keys = append(keys, cmp.Or(name, f.Name))
		}
	}
	return keys
}

// structOf gives the struct that a type holds through pointers, slices and arrays, or nil when it holds none or
// the struct writes its JSON itself.
func structOf(t reflect.Type) reflect.Type {
	for t != nil && (t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array) {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct || t.Implements(marshalerType) || reflect.PointerTo(t).Implements(marshalerType) {
		return nil
	}
	return t
}

var marshalerType = reflect.TypeFor[json.Marshaler]()

func (s *selection) write(fields, known []string, nest string) ([]byte, error) {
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
		if err := writeSelected(&out, s.objs[i], fields, known, nest); err != nil {
			return nil, err
		}
	}
	if !s.single {
		out.WriteByte(']')
	}
	return out.Bytes(), nil
}

func writeSelected(w io.Writer, o *object, fields, known []string, nest string) error {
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
		if f == nest && nest != "" {
			var err error
			if val, err = selectNested(val, fields, known, nest); err != nil {
				return err
			}
		}
		k, _ := json.Marshal(f)
		_, _ = w.Write(k)
		_, _ = io.WriteString(w, ":")
		_, _ = w.Write(val)
	}
	_, _ = io.WriteString(w, "}")
	return nil
}
