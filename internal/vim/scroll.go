package vim

import "github.com/ThreeDotsLabs/bento/internal/editor/buffer"

func cmdScroll(kind string) func(*cmdCtx) {
	return func(c *cmdCtx) {
		e := c.e
		d := e.doc()
		top, h := e.t.Viewport()
		h = maxInt(h, 1)
		last := d.last()
		heads := e.heads(d)
		primary := heads[0].Line
		half := h / 2
		if c.hasCount {
			half = c.count
		}
		newTop := top
		var move func(l int) int
		switch kind {
		case "<C-d>":
			if primary >= last {
				e.complete(false)
				return
			}
			newTop = minInt(top+half, maxInt(last-h+1, 0))
			move = func(l int) int { return l + half }
		case "<C-u>":
			if primary == 0 {
				e.complete(false)
				return
			}
			newTop = maxInt(top-half, 0)
			move = func(l int) int { return l - half }
		case "<C-f>":
			newTop = minInt(top+maxInt(h-2, 1)*c.count, last)
		case "<C-b>":
			newTop = maxInt(top-maxInt(h-2, 1)*c.count, 0)
		case "<C-e>":
			newTop = minInt(top+c.count, last)
		case "<C-y>":
			newTop = maxInt(top-c.count, 0)
		default:
			line := primary
			if c.hasCount {
				line = clampInt(c.count-1, 0, last)
				move = func(int) int { return line }
			}
			switch kind {
			case "zz":
				newTop = line - (h-1)/2
			case "zt":
				newTop = line
			case "zb":
				newTop = line - h + 1
			}
			newTop = maxInt(newTop, 0)
		}
		if move == nil {
			move = func(l int) int { return clampInt(l, newTop, minInt(newTop+h-1, last)) }
		}
		e.t.ScrollTo(newTop)
		firstNonBlank := kind == "<C-d>" || kind == "<C-u>" || kind == "<C-f>" || kind == "<C-b>"
		e.moveHeads(d, func(p Pos) Pos {
			l := clampInt(move(p.Line), 0, last)
			if l == p.Line {
				return p
			}
			if firstNonBlank {
				return Pos{Line: l, Col: d.firstNonBlank(l)}
			}
			return Pos{Line: l, Col: p.Col}
		})
		e.complete(false)
	}
}

func (e *Engine) heads(d *doc) []Pos {
	if isVisual(e.mode) {
		out := make([]Pos, len(e.vis))
		for i, v := range e.vis {
			out[i] = v.head
		}
		return out
	}
	var out []Pos
	for _, s := range e.carets(d) {
		out = append(out, s.Head)
	}
	return out
}

func (e *Engine) moveHeads(d *doc, f func(Pos) Pos) {
	if isVisual(e.mode) {
		for i := range e.vis {
			v := &e.vis[i]
			v.head = clampVisual(d, f(v.head), v.goal)
		}
		e.pushVisual(d)
		return
	}
	sels := e.carets(d)
	for i, s := range sels {
		p := d.clampNormal(f(s.Head))
		sels[i] = buffer.Selection{Anchor: p, Head: p, Goal: s.Goal}
	}
	e.setCarets(sels)
}
