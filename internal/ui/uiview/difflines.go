package uiview

import (
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type DiffLines struct {
	frame   uint64
	stamp   DiffLinesStamp
	entries map[diffLineKey]*diffLineEntry
}

type DiffLinesStamp struct {
	Size    unit.Sp
	Family  string
	Weight  string
	Metric  unit.Metric
	Palette theme.Mode
	Styled  bool
	Shaper  *text.Shaper
}

type diffLineKey struct {
	text   string
	height int
}

type diffLineEntry struct {
	ops  op.Ops
	call op.CallOp
	used uint64
}

func (c *DiffLines) NewFrame(stamp DiffLinesStamp) {
	if stamp != c.stamp {
		c.stamp = stamp
		c.Forget()
	}
	for k, e := range c.entries {
		if e.used < c.frame {
			delete(c.entries, k)
		}
	}
	c.frame++
}

func (c *DiffLines) Forget() { clear(c.entries) }

func (c *DiffLines) Draw(gtx layout.Context, text string, record func(gtx layout.Context)) {
	k := diffLineKey{text: text, height: gtx.Constraints.Max.Y}
	e, ok := c.entries[k]
	if !ok {
		if c.entries == nil {
			c.entries = make(map[diffLineKey]*diffLineEntry)
		}
		e = &diffLineEntry{}
		rgtx := gtx
		rgtx.Ops = &e.ops
		rgtx.Constraints = layout.Constraints{Max: gtx.Constraints.Max}
		rgtx.Constraints.Max.X = 1 << 24
		rec := op.Record(&e.ops)
		record(rgtx)
		e.call = rec.Stop()
		c.entries[k] = e
	}
	e.used = c.frame
	e.call.Add(gtx.Ops)
}
