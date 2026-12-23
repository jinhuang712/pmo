package cli

import (
	"bytes"
	"encoding/json"

	"github.com/jinhuang712/pmo/internal/engine"
)

// linkLines are the lines that a write prints on stdout, after its own, for each link in a body that it wrote again and
// for each one that it broke. They are part of the result, so an agent that throws stderr away sees them, and one that
// holds the old text of a body learns that pmo changed it. The write still exits with 0: it is done, and a break is a
// fact to report.
func linkLines(links engine.Links) []string {
	out := make([]string, 0, len(links.Kept)+len(links.Broken))
	for _, k := range links.Kept {
		out = append(out, "kept link in "+k.ID+": "+k.Was+" is now "+k.Now)
	}
	for _, b := range links.Broken {
		out = append(out, "broken link in "+b.ID+": "+b.Link+" is not found")
	}
	for _, b := range links.Lost {
		out = append(out, "lost link in "+b.ID+": "+b.Link+" reaches another heading now, since its own is gone")
	}
	return out
}

// withAside gives the JSON value of a write with what it dropped under "dropped", the links it wrote again under
// "kept_links", those it broke under "broken_links" and those that lost their heading under "lost_links", after the
// keys of its own result. A result that is no object is given as it is, under "result".
func withAside(v any, a aside) (any, error) {
	links := a.links
	lists := []struct {
		key string
		n   int
		v   any
	}{{droppedKey, len(a.dropped), a.dropped}, {"kept_links", len(links.Kept), links.Kept}, {"broken_links", len(links.Broken), links.Broken}, {"lost_links", len(links.Lost), links.Lost}}
	if len(a.dropped)+len(links.Kept)+len(links.Broken)+len(links.Lost) == 0 {
		return v, nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	body := keysOf(raw)
	for _, l := range lists {
		if l.n == 0 {
			continue
		}
		if body, err = withKey(body, l.key, l.v); err != nil {
			return nil, err
		}
	}
	return json.RawMessage(append(append([]byte{'{'}, body...), '}')), nil
}

// keysOf gives the keys and values of a JSON object without its braces, or a value that is no object under "result".
func keysOf(raw []byte) []byte {
	raw = bytes.TrimSpace(raw)
	if len(raw) >= 2 && raw[0] == '{' {
		return bytes.TrimSpace(raw[1 : len(raw)-1])
	}
	return append([]byte(`"result":`), raw...)
}

// withKey adds a key and its value after the keys of an object without its braces.
func withKey(body []byte, key string, v any) ([]byte, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if len(body) > 0 {
		body = append(body, ',')
	}
	body = append(append(append(body, '"'), key...), `":`...)
	return append(body, data...), nil
}

// aside is what a write did besides its own result, which it says after it: the results and proofs that it dropped,
// and the links of the bodies that it kept and broke.
type aside struct {
	dropped []engine.Dropped
	links   engine.Links
}

// asideOf is what a run of changes did besides its results.
func asideOf(a engine.Applied) aside {
	return aside{dropped: a.Dropped, links: engine.Links{Kept: a.KeptLinks, Broken: a.BrokenLinks, Lost: a.LostLinks}}
}

func (a aside) lines() []string { return append(droppedLines(a.dropped), linkLines(a.links)...) }

// printWrite prints the result of a write whose engine result has no room for its links: the text, or the value for
// --json, and the links of the bodies that the write kept and broke.
func (c *call) printWrite(text string, v any) error {
	if c.json {
		return c.printResult("", v, aside{links: c.links})
	}
	c.printf("%s", text)
	return c.printResult("", nil, aside{links: c.links})
}
