package cli

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// noIDsFlag asks a read for its output without internal references: titles, fields and words only, with a link
// named by the title of the item it leads to. Such an output holds nothing an agent could pass on to a person, so
// it carries no plain-language hint.
const noIDsFlag = "no-ids"

// The commands that take --no-ids: the reads that can say an item by its title, and the commands that print no
// reference at all, which the flag leaves as they are.
var (
	noIDsReads   = []string{"show", "list", "tree", "find", "board", "summary", "inbox", "tags"}
	noIDsAnyway  = []string{"version", "render", "dashboard", "skills", "uiux", "init", "upgrade", "docs"}
	noIDsRefused = map[string]string{
		"history":   "the changes it lists name the items they moved, linked or renamed by ID, and an item that is gone has no title left",
		"diff":      "the changes it lists name the items they moved, linked or renamed by ID, and an item that is gone has no title left",
		"matrix":    "its cells are the IDs of the items, and their titles do not fit in a cell",
		"check":     "a problem names the item that breaks a rule by its ID, so that it can be fixed",
		"conflicts": "a conflict names the item it is in by its ID, so that it can be settled",
		"text":      "it prints the store itself, which is made of IDs",
	}
)

// takesNoIDs says whether a command takes --no-ids. Help lists the flag by the same rule, so it offers it only where a
// run accepts it.
func takesNoIDs(name string) bool {
	return slices.Contains(noIDsReads, name) || slices.Contains(noIDsAnyway, name)
}

// checkNoIDs refuses --no-ids where a command cannot drop the references it prints, and with --json, which is read
// by scripts that need them.
func (a *app) checkNoIDs(name string) error {
	if !a.refs.Hides() {
		return nil
	}
	switch {
	case a.json:
		return noIDsWithJSON()
	case takesNoIDs(name):
		return nil
	case noIDsRefused[name] != "":
		return usageErr("%s does not take --%s: %s", name, noIDsFlag, noIDsRefused[name])
	}
	return usageErr("%s does not take --%s: a change prints the ID of the item it changed; the reads that take it are %s",
		name, noIDsFlag, strings.Join(noIDsReads, ", "))
}

// noIDsWithJSON refuses --no-ids with --json, on every command and on help alike.
func noIDsWithJSON() error {
	return usageErr("--%s and --json cannot go together: a script reads the IDs of the JSON", noIDsFlag)
}

// ref gives an ID or other reference to print, or "" under --no-ids, and counts it.
func (c *call) ref(id string) string { return c.refs.ID(id) }

// num gives the number of an item in the tree to print, "?" for one that has none yet, or "" under --no-ids.
func (c *call) num(n string) string {
	switch {
	case c.refs.Hides():
		return ""
	case n == "":
		return "?"
	case n == engine.NoNumber:
		return n
	}
	return c.refs.ID(n)
}

// body gives a body to print. Under --no-ids each [[id]] in it becomes the title of the item it leads to, and
// otherwise each one counts as a reference shown.
func (c *call) body(text string) string {
	if !c.refs.Hides() {
		return engine.MapRefs(text, func(id string) string { return "[[" + c.refs.ID(id) + "]]" })
	}
	return engine.MapRefs(text, func(id string) string {
		if c.titles == nil {
			c.titles, _ = c.engine().Titles()
		}
		if t, ok := c.titles[id]; ok {
			return t
		}
		return "a missing item"
	})
}

// markText counts the output of a change as showing a reference: it starts with the ID of the item it changed.
func (c *call) markText(text string) {
	if text != "" {
		c.refs.Mark()
	}
}

// refKeys are the keys of a JSON result whose values are IDs or numbers of items.
var refKeys = map[string]bool{"id": true, "ids": true, "number": true, "parent": true, "holds_up": true, "cells": true}

// markJSON counts a reference when the JSON that a command prints holds a key of refKeys with a value that is not
// empty, read from the value as it is printed.
func (c *call) markJSON(out []byte) {
	var v any
	if json.Unmarshal(out, &v) == nil && holdsRef(v) {
		c.refs.Mark()
	}
}

func holdsRef(v any) bool {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if (refKeys[k] && !emptyJSON(val)) || holdsRef(val) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(t, holdsRef)
	}
	return false
}

func emptyJSON(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return t == "" || t == engine.NoNumber
	case []any:
		return len(t) == 0
	case map[string]any:
		return len(t) == 0
	}
	return false
}
