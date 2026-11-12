package buffer

type AnchorID int

type anchor struct {
	pos  Pos
	bias Bias
}

func (b *Buffer) AddAnchor(p Pos, bias Bias) AnchorID {
	b.nextAnchor++
	b.anchors[b.nextAnchor] = anchor{pos: b.ClampPos(p), bias: bias}
	return b.nextAnchor
}

func (b *Buffer) Anchor(id AnchorID) (Pos, bool) {
	a, ok := b.anchors[id]
	return a.pos, ok
}

func (b *Buffer) MoveAnchor(id AnchorID, p Pos) {
	if a, ok := b.anchors[id]; ok {
		a.pos = b.ClampPos(p)
		b.anchors[id] = a
	}
}

func (b *Buffer) RemoveAnchor(id AnchorID) { delete(b.anchors, id) }
