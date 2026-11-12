package ui

import (
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type diffLines struct {
	frame   uint64
	stamp   diffLinesStamp
	entries map[diffLineKey]*diffLineEntry
}

type diffLinesStamp struct {
	size    unit.Sp
	family  string
	weight  string
	metric  unit.Metric
	palette theme.Mode
	styled  bool
	shaper  *text.Shaper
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

const diffLineMaxBytes = 4096

func (c *diffLines) newFrame(stamp diffLinesStamp) {
	if stamp != c.stamp {
		c.stamp = stamp
		c.forget()
	}
	for k, e := range c.entries {
		if e.used < c.frame {
			delete(c.entries, k)
		}
	}
	c.frame++
}

func (c *diffLines) forget() { clear(c.entries) }

func (c *diffLines) draw(gtx layout.Context, text string, record func(gtx layout.Context)) {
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
