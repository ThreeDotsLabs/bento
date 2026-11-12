package cursorkeep

import (
	"fmt"
	"reflect"
	"time"
	"unsafe"

	gioapp "gioui.org/app"
	"gioui.org/io/pointer"
)

func shapeOf(w *gioapp.Window) (*pointer.Cursor, bool) {
	f := reflect.ValueOf(w).Elem().FieldByName("cursor")
	if !f.IsValid() || f.Type() != reflect.TypeFor[pointer.Cursor]() || !f.CanAddr() {
		return nil, false
	}
	return (*pointer.Cursor)(unsafe.Pointer(f.UnsafeAddr())), true
}

var kept = [...]struct {
	shape pointer.Cursor
	name  string
}{
	{pointer.CursorText, "text"},
	{pointer.CursorPointer, "hand"},
	{pointer.CursorColResize, "column resize"},
	{pointer.CursorRowResize, "row resize"},
	{pointer.CursorGrab, "open hand"},
	{pointer.CursorGrabbing, "closed hand"},
}

func number(c pointer.Cursor) int {
	for i, k := range kept {
		if k.shape == c {
			return i + 1
		}
	}
	return 0
}

func name(c pointer.Cursor) string {
	if n := number(c); n > 0 {
		return kept[n-1].name
	}
	return ""
}

const (
	afterNothing = iota
	afterKey
	afterClick
	afterScroll
	afterFocus
)

func line(at time.Time, c pointer.Cursor, onScreen bool, after int, ms int) string {
	found := "AppKit had set the arrow"
	if onScreen {
		found = "the screen showed the arrow"
	}
	before := "after nothing but pointer moves"
	switch after {
	case afterKey:
		before = fmt.Sprintf("%d ms after a key press", ms)
	case afterClick:
		before = fmt.Sprintf("%d ms after a click", ms)
	case afterScroll:
		before = fmt.Sprintf("%d ms after a scroll", ms)
	case afterFocus:
		before = fmt.Sprintf("%d ms after the window took the keyboard", ms)
	}
	return fmt.Sprintf("%s put back %s: %s, %s\n", at.UTC().Format(time.RFC3339), name(c), found, before)
}
