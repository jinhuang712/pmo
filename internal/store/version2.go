package store

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// What version 2 of the format adds to version 1: values on a link, and the settings of the project.

// DeliveryLink is the type of link by which a checkpoint delivers an item. In version 2 it carries the place of the
// item in the work of the checkpoint, as the value StepKey.
const DeliveryLink = "delivers"

// StepKey is the key of the value on a link that holds the place of its target in the work of the item that holds it.
const StepKey = "step"

// ResultKey is the key of the value on a must-pass link that records whether the target passed for this item.
const ResultKey = "result"

// WriteSetting is the setting that names a doc of the plan that the project wants as a file. It may repeat.
const WriteSetting = "write"

// I18nSetting names a JSON translation file for the dashboard, relative to the store.
const I18nSetting = "translations"

// DocsDirSetting names an optional subfolder (relative to the store) for root generated preset docs.
const DocsDirSetting = "docs-dir"

// LinkValue is the value of a key on a link of the item, or "" when it has none.
func (it *Item) LinkValue(l Link, key string) string {
	for _, kv := range it.LinkValues[l] {
		if kv.Key == key {
			return kv.Value
		}
	}
	return ""
}

// SetLinkValue sets the value of a key on a link that the item holds. An empty value removes the key.
func (it *Item) SetLinkValue(l Link, key, value string) {
	vals := slices.DeleteFunc(slices.Clone(it.LinkValues[l]), func(kv KV) bool { return kv.Key == key })
	if value != "" {
		vals = append(vals, KV{key, value})
		sort.Slice(vals, func(i, j int) bool { return vals[i].Key < vals[j].Key })
	}
	if len(vals) == 0 {
		delete(it.LinkValues, l)
		return
	}
	if it.LinkValues == nil {
		it.LinkValues = map[Link][]KV{}
	}
	it.LinkValues[l] = vals
}

// parseLink reads the value of a link line: a type, a target, and in version 2 the values the link carries.
func parseLink(it *Item, val string, version int) error {
	f := strings.Fields(val)
	if len(f) < 2 || (version < 2 && len(f) != 2) {
		return fmt.Errorf("a link is \"<type> <id>\", found %q", val)
	}
	l := Link{f[0], f[1]}
	vals, err := linkValues(f[2:])
	if err != nil {
		return fmt.Errorf("link %s %s: %w", l.Type, l.Target, err)
	}
	if it.HasLink(l) {
		if !slices.Equal(it.LinkValues[l], vals) {
			return fmt.Errorf("link %s %s appears twice with different values", l.Type, l.Target)
		}
		return nil
	}
	it.Links = append(it.Links, l)
	for _, kv := range vals {
		it.SetLinkValue(l, kv.Key, kv.Value)
	}
	return nil
}

// linkValues reads the values written after the target of a link, each one <key>=<value>.
func linkValues(words []string) ([]KV, error) {
	var out []KV
	for _, w := range words {
		k, v, ok := strings.Cut(w, "=")
		switch {
		case !ok:
			return nil, fmt.Errorf("a value is \"<key>=<value>\", found %q", w)
		case !isKey(k):
			return nil, fmt.Errorf("%q is not a valid key", k)
		case v == "":
			return nil, fmt.Errorf("the value of %q is empty", k)
		case slices.ContainsFunc(out, func(kv KV) bool { return kv.Key == k }):
			return nil, fmt.Errorf("key %q appears twice", k)
		}
		out = append(out, KV{k, v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// linkLine writes a link, with its values when the store is of version 2.
func linkLine(it *Item, l Link, version int) string {
	line := "link: " + l.Type + " " + l.Target
	if version < 2 {
		return line
	}
	for _, kv := range it.LinkValues[l] {
		if kv.Value != "" && !strings.ContainsAny(kv.Value, " \t\r\n") {
			line += " " + kv.Key + "=" + kv.Value
		}
	}
	return line
}

// checkItemKey refuses, in version 2, the keys an item may not hold.
func checkItemKey(key string, version int) error {
	switch {
	case version < 2:
		return nil
	case key == "step":
		return errors.New("an item has no field step in version 2; its place in the work of a checkpoint is the value step on the link that delivers it")
	case key == WriteSetting:
		return errors.New("write is a setting of the project, and the settings stand before the first item")
	case key == I18nSetting:
		return errors.New("translations is a setting of the project, and the settings stand before the first item")
	case key == DocsDirSetting:
		return errors.New("docs-dir is a setting of the project, and the settings stand before the first item")
	}
	return nil
}

// parseSetting reads a line of the settings, which stand between the first line and the first item.
func (m *Model) parseSetting(line string) error {
	key, rest, ok := strings.Cut(line, ": ")
	if !ok {
		return fmt.Errorf("expected a setting \"key: value\" or an item, found %q", line)
	}
	val := strings.TrimSpace(rest)
	switch {
	case !isKey(key):
		return fmt.Errorf("%q is not a valid key", key)
	case val == "":
		return fmt.Errorf("the value of %q is empty", key)
	case key == WriteSetting && !ValidPath(val):
		return fmt.Errorf("write %q: %s", val, PathRules)
	case key == I18nSetting && !ValidPath(val):
		return fmt.Errorf("translations %q: %s", val, PathRules)
	case key == DocsDirSetting && !ValidPath(val):
		return fmt.Errorf("docs-dir %q: %s", val, PathRules)
	}
	m.Settings = append(m.Settings, KV{key, val})
	return nil
}

// sortedSettings is the canonical order of the settings: every write by value, then every other key sorted by key
// and value.
func sortedSettings(in []KV) []KV {
	out := sortedKVs(in)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Key == WriteSetting && out[j].Key != WriteSetting })
	return out
}

// Setting lists the values of a setting, in order.
func (m *Model) Setting(key string) []string {
	var out []string
	for _, kv := range sortedSettings(m.Settings) {
		if kv.Key == key {
			out = append(out, kv.Value)
		}
	}
	return out
}

// AddSetting adds a value to a setting that may repeat, and reports whether it changed anything.
func (m *Model) AddSetting(key, value string) bool {
	if slices.Contains(m.Settings, KV{key, value}) {
		return false
	}
	m.Settings = sortedSettings(append(m.Settings, KV{key, value}))
	return true
}

// RemoveSetting removes a value of a setting, and reports whether it changed anything.
func (m *Model) RemoveSetting(key, value string) bool {
	n := len(m.Settings)
	m.Settings = slices.DeleteFunc(slices.Clone(m.Settings), func(kv KV) bool { return kv == KV{key, value} })
	return len(m.Settings) != n
}

// SameSettings says whether two models have the same settings.
func SameSettings(a, b *Model) bool {
	return slices.Equal(sortedSettings(a.Settings), sortedSettings(b.Settings))
}
