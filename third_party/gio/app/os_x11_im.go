// SPDX-License-Identifier: Unlicense OR MIT

//go:build ((linux && !android) || freebsd || openbsd) && !nox11

package app

// bento: X11's input method, XIM (BENTO.md, Input methods on Linux).
// The window opens the server XMODIFIERS names, with an input context
// that gets the preedit by callbacks (on-the-spot) and so draws it as
// Wayland's: through textInput.apply. The context has the focus only
// while a handler that takes text has the keyboard; then XFilterEvent
// hands the keys to the server, and one it takes never comes as a key
// press too. No server named, none running, or one that goes away:
// no input context, and typing is as it was.

/*
#include <stdint.h>
#include <stdlib.h>
#include <X11/Xlib.h>
#include <X11/Xutil.h>

extern XIM gio_x11_open_im(Display *dpy);
extern int gio_x11_im_has_style(XIM im, XIMStyle style);
extern XIC gio_x11_create_ic(XIM im, Window win, int callbacks, uintptr_t handle);
extern int gio_x11_set_spot(XIC ic, int x, int y);
extern void gio_x11_on_im_destroy(XIM im, uintptr_t handle);
extern Atom gio_x11_watch_im_servers(Display *dpy);
*/
import "C"

import (
	"image"
	"os"
	"runtime/cgo"
	"unicode/utf8"
	"unsafe"

	"gioui.org/io/key"
)

// x11IM is a window's input method.
type x11IM struct {
	xim C.XIM
	ic  C.XIC
	// handle names the window to Xlib's callbacks.
	handle cgo.Handle
	// servers is the root window's property where servers sign in,
	// once the window watches it; retry says to try opening again when
	// the pending events are read: a server came up or went away.
	servers C.Atom
	retry   bool
	// callbacks says the server sends the preedit to draw (on-the-spot);
	// without, it draws the preedit in a window of its own.
	callbacks bool
	// wantText says a handler that takes text has the keyboard, hint
	// what kind of text, and focused that the input context has the
	// focus for it.
	wantText, focused bool
	hint              key.InputHint
	// ti applies what the server sends, as Wayland's text input does;
	// pre is the preedit the server sends as changes.
	ti  textInput
	pre ximPreedit
	// spot is the caret last told.
	spot    image.Point
	hasSpot bool
	// buf is where a commit's text is read.
	buf []byte
	// taken are the keys whose press the server took.
	taken x11TakenKeys
}

// x11TakenKeys are the keys down whose press the input method took
// (XFilterEvent): such a key's release is no key event either, or a
// handler would see keys let go that were never pressed.
type x11TakenKeys [256 / 8]byte

// took marks a press the method took.
func (t *x11TakenKeys) took(keycode uint32) {
	if keycode < 256 {
		t[keycode/8] |= 1 << (keycode % 8)
	}
}

// press is a press that came through: the method handed the key back,
// and its release is the keyboard's again.
func (t *x11TakenKeys) press(keycode uint32) {
	if keycode < 256 {
		t[keycode/8] &^= 1 << (keycode % 8)
	}
}

// release reports whether a release is of a key the method took, and
// forgets the key.
func (t *x11TakenKeys) release(keycode uint32) bool {
	if keycode >= 256 || t[keycode/8]&(1<<(keycode%8)) == 0 {
		return false
	}
	t[keycode/8] &^= 1 << (keycode % 8)
	return true
}

// openIM opens the input method's server, and watches for one to come
// up. Xlib's own input method (no server named, or the one it
// falls back to while the server is away) offers no preedit callbacks
// and is left closed: xkbcommon composes dead keys, as before.
func (w *x11Window) openIM() {
	im := &w.im
	if im.xim != nil || !ximWanted(os.Getenv("XMODIFIERS")) {
		return
	}
	if im.handle == 0 {
		im.handle = cgo.NewHandle(w)
	}
	xim := C.gio_x11_open_im(w.x)
	callbacks := false
	if xim != nil {
		callbacks = C.gio_x11_im_has_style(xim, C.XIMStyle(C.XIMPreeditCallbacks|C.XIMStatusNothing)) != 0
		position := C.gio_x11_im_has_style(xim, C.XIMStyle(C.XIMPreeditPosition|C.XIMStatusNothing)) != 0
		if !callbacks && !position {
			// Xlib's own: it offers neither.
			C.XCloseIM(xim)
			xim = nil
		}
	}
	if im.servers == 0 {
		im.servers = C.gio_x11_watch_im_servers(w.x)
	}
	if xim == nil {
		return
	}
	ic := C.gio_x11_create_ic(xim, w.xw, C.int(b2i(callbacks)), C.uintptr_t(im.handle))
	if ic == nil {
		C.XCloseIM(xim)
		return
	}
	im.callbacks = callbacks
	C.gio_x11_on_im_destroy(xim, C.uintptr_t(im.handle))
	im.xim, im.ic = xim, ic
	im.focused, im.hasSpot = false, false
	im.ti = textInput{}
	im.pre.clear()
	w.focusIC()
}

// closeIM lets go of the input method with the window.
func (w *x11Window) closeIM() {
	im := &w.im
	if im.ic != nil {
		C.XDestroyIC(im.ic)
		im.ic = nil
	}
	if im.xim != nil {
		C.XCloseIM(im.xim)
		im.xim = nil
	}
	if im.handle != 0 {
		im.handle.Delete()
		im.handle = 0
	}
}

// focusIC gives the input context the focus while the window has it
// and a handler that takes text has the keyboard, and takes it away
// otherwise: with a list or a button focused the server gets no key.
func (w *x11Window) focusIC() {
	im := &w.im
	if im.ic == nil {
		return
	}
	want := w.config.Focused && tiMethodFor(im.wantText, im.hint)
	if want == im.focused {
		return
	}
	im.focused = want
	if want {
		C.XSetICFocus(im.ic)
		w.tellSpot()
		return
	}
	w.resetIC()
	C.XUnsetICFocus(im.ic)
}

// resetIC makes the server forget what it composes. What was composing
// stays where it is as text, as on macOS; a handler that keeps no text
// is told the preedit is gone.
func (w *x11Window) resetIC() {
	im := &w.im
	if im.ic == nil {
		return
	}
	if s := C.Xutf8ResetIC(im.ic); s != nil {
		C.XFree(unsafe.Pointer(s))
	}
	im.pre.clear()
	im.ti.end(w.w)
}

// tellSpot tells the server where the caret is.
func (w *x11Window) tellSpot() {
	im := &w.im
	if im.ic == nil || !im.focused {
		return
	}
	r, ok := tiCaretRect(w.w.EditorState(), 1)
	if !ok {
		return
	}
	// The spot is the caret's foot: the method's window goes under it.
	spot := image.Pt(r.Min.X, r.Max.Y)
	if im.hasSpot && spot == im.spot {
		return
	}
	im.spot, im.hasSpot = spot, true
	C.gio_x11_set_spot(im.ic, C.int(spot.X), C.int(spot.Y))
}

// imCommit reads the text the server commits with a key press that
// has no key (keycode 0), and types it. It reports false for any other
// press: that one is the keyboard's.
func (w *x11Window) imCommit(kevt *C.XKeyPressedEvent) bool {
	im := &w.im
	if im.ic == nil || kevt.keycode != 0 {
		return false
	}
	if len(im.buf) == 0 {
		im.buf = make([]byte, 256)
	}
	var status C.int
	n := C.Xutf8LookupString(im.ic, kevt, (*C.char)(unsafe.Pointer(&im.buf[0])), C.int(len(im.buf)), nil, &status)
	if status == C.XBufferOverflow {
		im.buf = make([]byte, int(n)+1)
		n = C.Xutf8LookupString(im.ic, kevt, (*C.char)(unsafe.Pointer(&im.buf[0])), C.int(len(im.buf)), nil, &status)
	}
	if (status == C.XLookupChars || status == C.XLookupBoth) && n > 0 {
		if text := string(im.buf[:n]); utf8.ValidString(text) {
			im.ti.apply(w.w, im.pre.change(text))
		}
	}
	return true
}

// imServersChanged is a change of a property of the root window: when
// it is the one where servers sign in and no input method is open, the
// window tries again.
func (w *x11Window) imServersChanged(atom C.Atom) {
	im := &w.im
	if im.servers != 0 && atom == im.servers && im.xim == nil {
		im.retry = true
	}
}

// imAfterEvents is run when the pending events are read: a server that
// came up is opened, one that went away is waited for.
func (w *x11Window) imAfterEvents() {
	im := &w.im
	if !im.retry {
		return
	}
	im.retry = false
	w.openIM()
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func x11WindowFor(client C.XPointer) *x11Window {
	if client == nil {
		return nil
	}
	w, _ := cgo.Handle(uintptr(unsafe.Pointer(client))).Value().(*x11Window)
	return w
}

//export gio_onXIMPreeditStart
func gio_onXIMPreeditStart(ic C.XIC, client C.XPointer, call C.XPointer) C.int {
	// No limit on the preedit's length.
	return -1
}

//export gio_onXIMPreeditDone
func gio_onXIMPreeditDone(ic C.XIC, client C.XPointer, call C.XPointer) {
	w := x11WindowFor(client)
	if w == nil || w.im.ic != ic {
		return
	}
	w.im.ti.apply(w.w, w.im.pre.clear())
}

//export gio_onXIMPreeditDraw
func gio_onXIMPreeditDraw(ic C.XIC, client C.XPointer, call C.XPointer) {
	w := x11WindowFor(client)
	if w == nil || w.im.ic != ic || call == nil {
		return
	}
	d := (*C.XIMPreeditDrawCallbackStruct)(unsafe.Pointer(call))
	text, hasText := ximText(d.text)
	w.im.ti.apply(w.w, w.im.pre.draw(int(d.caret), int(d.chg_first), int(d.chg_length), text, hasText))
}

//export gio_onXIMPreeditCaret
func gio_onXIMPreeditCaret(ic C.XIC, client C.XPointer, call C.XPointer) {
	w := x11WindowFor(client)
	if w == nil || w.im.ic != ic || call == nil {
		return
	}
	c := (*C.XIMPreeditCaretCallbackStruct)(unsafe.Pointer(call))
	if c.direction != C.XIMAbsolutePosition {
		// The other directions ask the client where a move would
		// land; the servers that send the caret send it absolute.
		c.position = C.int(w.im.pre.caret)
		return
	}
	w.im.ti.apply(w.w, w.im.pre.moveCaret(int(c.position)))
}

//export gio_onXIMDestroy
func gio_onXIMDestroy(xim C.XIM, client C.XPointer, call C.XPointer) {
	w := x11WindowFor(client)
	if w == nil {
		return
	}
	// Xlib frees the input method and its contexts itself.
	im := &w.im
	im.xim, im.ic, im.focused = nil, nil, false
	im.pre.clear()
	im.ti.end(w.w)
	im.retry = true
}

// ximText is the string of a preedit change, and whether it has one:
// a change may carry only the look of what stands.
func ximText(t *C.XIMText) (string, bool) {
	if t == nil {
		return "", false
	}
	// The union of a multi-byte and a wide string: both are pointers.
	p := *(*unsafe.Pointer)(unsafe.Pointer(&t.string))
	if p == nil {
		return "", false
	}
	if t.encoding_is_wchar != 0 {
		wide := unsafe.Slice((*C.wchar_t)(p), int(t.length))
		runes := make([]rune, len(wide))
		for i, r := range wide {
			runes[i] = rune(r)
		}
		return string(runes), true
	}
	s := C.GoString((*C.char)(p))
	if !utf8.ValidString(s) {
		return "", false
	}
	return s, true
}

func (w *x11Window) imShowTextInput(show bool) {
	w.im.wantText = show
	w.focusIC()
}

func (w *x11Window) imSetInputHint(hint key.InputHint) {
	w.im.hint = hint
	w.focusIC()
}

func (w *x11Window) imEditorStateChanged(old, new editorState) {
	im := &w.im
	if im.ic == nil || !im.focused {
		return
	}
	if tiStateChanged(old, new, im.ti.preedit != "") == tiRestart {
		w.resetIC()
	}
	w.tellSpot()
}
