package cli

import (
	"encoding/json"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

// A group of the second key holds the items, a group of the first holds the groups, and a count holds no items.
func TestGroupsInJSONHoldItemsAtTheInnermostLevel(t *testing.T) {
	items := []json.RawMessage{json.RawMessage(`{"id":"a"}`), json.RawMessage(`{"id":"b"}`)}
	groups := []engine.Group{{Value: "x", Rows: []int{0, 1}, Groups: []engine.Group{{Value: "y", Rows: []int{1}}}}}
	out, err := json.Marshal(groupsJSON(groups, items))
	if err != nil || string(out) != `[{"value":"x","count":2,"groups":[{"value":"y","count":1,"items":[{"id":"b"}]}]}]` {
		t.Errorf("groups: %s %v", out, err)
	}
	out, err = json.Marshal(groupsJSON(groups[0].Groups, nil))
	if err != nil || string(out) != `[{"value":"y","count":1}]` {
		t.Errorf("counts: %s %v", out, err)
	}
	if c := countCell(0); c != nil {
		t.Errorf("an empty cell: %v", c)
	}
}
