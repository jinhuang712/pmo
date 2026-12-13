package cli

import (
	"bytes"
	"encoding/json"

	"github.com/jinhuang712/pmo/internal/engine"
)

// brokenLines are the lines that a write prints on stdout, after its own, for each link in a body that it broke. They
// are part of the result, so an agent that throws stderr away sees them, and the write still exits with 0: it is done,
// and the break is a fact to report.
func brokenLines(broken []engine.BrokenLink) []string {
	out := make([]string, len(broken))
	for i, b := range broken {
		out[i] = "broken link in " + b.ID + ": " + b.Link + " is not found"
	}
	return out
}

// withBroken gives the JSON value of a write with the links it broke under "broken_links", after the keys of its own
// result. A result that is no object is given as it is, under "result".
func withBroken(v any, broken []engine.BrokenLink) (any, error) {
	if len(broken) == 0 {
		return v, nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	links, err := json.Marshal(broken)
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) < 2 || raw[0] != '{' {
		return map[string]json.RawMessage{"result": raw, "broken_links": links}, nil
	}
	body := bytes.TrimSpace(raw[1 : len(raw)-1])
	out := append([]byte{'{'}, body...)
	if len(body) > 0 {
		out = append(out, ',')
	}
	out = append(out, `"broken_links":`...)
	out = append(append(out, links...), '}')
	return json.RawMessage(out), nil
}
