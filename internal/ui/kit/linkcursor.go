package kit

import (
	"gioui.org/io/pointer"
	"gioui.org/op"
)

func LinkCursor(ops *op.Ops) {
	pointer.CursorPointer.Add(ops)
}
