package cli

import (
	"reflect"
	"slices"

	"github.com/jinhuang712/pmo/internal/engine"
)

// The JSON results that no engine type gives. Each is a struct, so that the keys of a result are those of its type, which
// help lists and --select checks. The fields stand in the order that encoding/json wrote the maps they replace.

// attachedJSON is what attach and detach say of an item.
type attachedJSON struct {
	FileRoles map[string]string `json:"file_roles,omitempty"`
	Files     []string          `json:"files"`
	ID        string            `json:"id"`
}

// mergedJSON is what merge says.
type mergedJSON struct {
	From  string `json:"from"`
	Into  string `json:"into"`
	Title string `json:"title"`
}

// editedJSON is what edit says.
type editedJSON struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// linkedJSON is what link says: the ends, and the result, trigger and step that it set.
type linkedJSON struct {
	From    string `json:"from"`
	Result  string `json:"result,omitempty"`
	Step    string `json:"step,omitempty"`
	To      string `json:"to"`
	Trigger string `json:"trigger,omitempty"`
	Type    string `json:"type"`
}

// unlinkedJSON is what unlink says.
type unlinkedJSON struct {
	From string `json:"from"`
	To   string `json:"to"`
	Type string `json:"type"`
}

// removedJSON is what rm says.
type removedJSON struct {
	Removed string `json:"removed"`
	Title   string `json:"title"`
}

// orderedJSON is what order says.
type orderedJSON struct {
	Ordered []string `json:"ordered"`
}

// renamedJSON is what rename says.
type renamedJSON struct {
	From  string `json:"from"`
	Title string `json:"title"`
	To    string `json:"to"`
}

// taggedJSON is the tags of one item.
type taggedJSON struct {
	ID   string   `json:"id"`
	Tags []string `json:"tags"`
}

// droppedTagsJSON is what tag --into and untag --everywhere say.
type droppedTagsJSON struct {
	Items []engine.Tagged `json:"items"`
}

// renamedTagsJSON is what tag --rename and tag --into say.
type renamedTagsJSON struct {
	From  []string     `json:"from"`
	Items []taggedJSON `json:"items"`
	To    string       `json:"to"`
}

// importedJSON is what import says.
type importedJSON struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Sections int    `json:"sections"`
}

// pathJSON is what dashboard says: the file it wrote.
type pathJSON struct {
	Path string `json:"path"`
}

// countJSON is the result of list, tree and the other commands that count with --count.
type countJSON struct {
	Count int `json:"count"`
}

// versionJSON is what version says.
type versionJSON struct {
	Format  int               `json:"format"`
	Formats []int             `json:"formats"`
	Packed  int               `json:"packed"`
	Pmo     string            `json:"pmo"`
	Store   *engine.StoreForm `json:"store,omitempty"`
}

// skillsJSON is what skills says with no argument.
type skillsJSON struct {
	Agents []engine.SkillStatus `json:"agents"`
	Pmo    string               `json:"pmo"`
}

// installedJSON is what skills install says.
type installedJSON struct {
	DryRun  bool                  `json:"dry_run"`
	Pmo     string                `json:"pmo"`
	Skipped []engine.SkillSkipped `json:"skipped"`
	Written []engine.SkillWritten `json:"written"`
}

// linkKeys are the keys that a write adds to its result when it kept, broke or lost a link in a body.
var linkKeys = []string{"kept_links", "broken_links", "lost_links"}

// typeKeys gives the top-level keys of the JSON result of the type T, or of the objects of a slice of T, each once: a
// field of an embedded struct that an outer field of the same name hides is one key.
func typeKeys[T any]() []string { return unionKeys(jsonKeys(reflect.TypeFor[T]())) }

// writeTypeKeys gives the keys of the JSON result of a write whose value has the type T: those of T, and the keys of the
// links in bodies that the write kept, broke and lost.
func writeTypeKeys[T any]() []string {
	keys := slices.Concat(typeKeys[T](), linkKeys)
	if k := reflect.TypeFor[T]().Kind(); k == reflect.Slice || k == reflect.Array {
		keys = unionKeys(keys, []string{"result"})
	}
	return keys
}

// unionKeys joins the keys of several results into one list, each key once, in the order they are first seen. A
// command that prints one shape for one set of arguments and another for the rest has the union of their keys.
func unionKeys(lists ...[]string) []string {
	var out []string
	for _, l := range lists {
		for _, k := range l {
			if !slices.Contains(out, k) {
				out = append(out, k)
			}
		}
	}
	return out
}
