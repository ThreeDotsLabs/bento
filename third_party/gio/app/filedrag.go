// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"gioui.org/f32"
	"gioui.org/io/key"
)

// Files dragged over a window from the system's file manager (bento:
// only on macOS so far). While they are over it every move is also a
// pointer.Move, so a handler learns the place in its own coordinates.

// FileDragKind is where a drag of files is.
type FileDragKind int

const (
	// FileDragLeave: the files left the window, or the drag ended.
	FileDragLeave FileDragKind = iota
	// FileDragOver: the files are over the window at Position.
	FileDragOver
	// FileDrop: they were let go at Position.
	FileDrop
)

// FileDragEvent is a drag of files over a window: the paths, where (in
// the window's pixels) and the modifier keys held.
type FileDragEvent struct {
	Kind      FileDragKind
	Position  f32.Point
	Paths     []string
	Modifiers key.Modifiers
}

// FileDragAnswer is what the window would do with the files: shown by
// the system's pointer while they are over it.
type FileDragAnswer int

const (
	FileDragRefuse FileDragAnswer = iota
	FileDragCopy
	FileDragMove
)

// FileDrag, when set, hears drags of files over a window, on the
// system's main thread, and answers what a drop there does.
var FileDrag func(FileDragEvent) FileDragAnswer
