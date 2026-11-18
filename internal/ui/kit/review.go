package kit

import "gioui.org/widget"

func SetEditorText(e *widget.Editor, text string) {
	e.SetText(text)
	n := e.Len()
	e.SetCaret(n, n)
}
