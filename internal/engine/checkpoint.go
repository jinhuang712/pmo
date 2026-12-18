package engine

import (
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// namedCheckpoint finds the checkpoint that a flag names.
func (e *Engine) namedCheckpoint(x *index.Index, flag, ref string) (index.Row, error) {
	id, err := x.Resolve(ref)
	if err != nil {
		return index.Row{}, fail("%s: %w", flag, err)
	}
	r, _, err := x.Get(id)
	if err == nil && r.Kind != e.p.CheckpointKind() {
		err = fail("%s: %s is %s %s and not a %s", flag, id, preset.Article(r.Kind), r.Kind, e.p.CheckpointKind())
	}
	return r, err
}

// deliverers lists the checkpoints that deliver an item.
func (e *Engine) deliverers(x *index.Index, id string) ([]index.Row, error) {
	in, err := x.LinksIn(id)
	if err != nil {
		return nil, err
	}
	var out []index.Row
	for _, ed := range in {
		if ed.Type == e.p.DeliveryLink {
			out = append(out, ed.Other)
		}
	}
	return out, nil
}
