package buffer

import (
	"slices"
	"time"
)

const mergeWindow = 300 * time.Millisecond

type txn struct {
	id      uint64
	kind    EditKind
	at      time.Time
	batches []batch
	before  []Selection
	after   []Selection
}

type batch struct {
	forward, inverse []Edit
}

func (b *Buffer) record(bt batch, before []Selection, kind EditKind, at time.Time) {
	b.redo = nil
	if b.grouped {
		top := b.undo[len(b.undo)-1]
		top.batches = append(top.batches, bt)
		top.at = at
		top.after = nil
		top.id = b.nextTxnID()
		return
	}
	b.grouped = b.grouping
	if n := len(b.undo); n > 0 && b.merge && kind != KindOther {
		top := b.undo[n-1]
		if gap := at.Sub(top.at); top.kind == kind && gap >= 0 && gap <= mergeWindow {
			top.batches = append(top.batches, bt)
			top.at = at
			top.after = nil
			top.id = b.nextTxnID()
			return
		}
	}
	b.undo = append(b.undo, &txn{
		id:      b.nextTxnID(),
		kind:    kind,
		at:      at,
		batches: []batch{bt},
		before:  slices.Clone(before),
	})
	b.merge = true
}

func (b *Buffer) nextTxnID() uint64 {
	b.lastTxn++
	return b.lastTxn
}

func (b *Buffer) SetSelectionsAfter(after []Selection) {
	if n := len(b.undo); n > 0 {
		b.undo[n-1].after = slices.Clone(after)
	}
}

func (b *Buffer) AsOneStep(edit func()) {
	if b.grouping {
		edit()
		return
	}
	b.grouping = true
	defer func() { b.grouping, b.grouped = false, false }()
	edit()
}

func (b *Buffer) BreakUndo() { b.merge = false }

func (b *Buffer) CanUndo() bool { return len(b.undo) > 0 }

func (b *Buffer) CanRedo() bool { return len(b.redo) > 0 }

func (b *Buffer) Undo() ([]Selection, bool) {
	n := len(b.undo)
	if n == 0 {
		return nil, false
	}
	t := b.undo[n-1]
	b.undo = b.undo[:n-1]
	for i := len(t.batches) - 1; i >= 0; i-- {
		b.apply(place(t.batches[i].inverse))
	}
	b.redo = append(b.redo, t)
	b.merge = false
	return slices.Clone(t.before), true
}

func (b *Buffer) Redo() ([]Selection, bool) {
	n := len(b.redo)
	if n == 0 {
		return nil, false
	}
	t := b.redo[n-1]
	b.redo = b.redo[:n-1]
	for _, bt := range t.batches {
		b.apply(place(bt.forward))
	}
	b.undo = append(b.undo, t)
	b.merge = false
	return slices.Clone(t.after), true
}
