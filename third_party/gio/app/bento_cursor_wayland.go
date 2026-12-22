// SPDX-License-Identifier: Unlicense OR MIT

//go:build ((linux && !android) || freebsd) && !nowayland

package app

// The pointer's cursor on Wayland (bento: BENTO.md, The cursor on
// Wayland). Two ways, picked per display:
//
//   - by name: the compositor offers cursor-shape-v1, so the window names
//     the shape and the compositor draws it at the desktop's own theme,
//     size and scale, fractional ones too;
//   - from the theme: without it, the window draws the theme's picture on
//     a surface of its own, at the desktop's size (themeCursorSize) and
//     at the scale of the monitors the window is on, the picture's buffer
//     scale and its tip taken from that one scale.

// The protocol code (BENTO.md, The cursor on Wayland, says which XML
// and why the header's calls are written as wayland-scanner 1.18 does):
//go:generate wayland-scanner client-header /usr/share/wayland-protocols/staging/cursor-shape/cursor-shape-v1.xml wayland_cursor_shape.h
//go:generate wayland-scanner private-code /usr/share/wayland-protocols/staging/cursor-shape/cursor-shape-v1.xml wayland_cursor_shape.c
//go:generate wayland-scanner private-code /usr/share/wayland-protocols/stable/tablet/tablet-v2.xml wayland_tablet.c
//go:generate sed -i "1s;^;//go:build ((linux \\&\\& !android) || freebsd) \\&\\& !nowayland\\n\\n;" wayland_cursor_shape.c wayland_tablet.c

/*
#include <stdlib.h>
#include <wayland-client.h>
#include <wayland-cursor.h>
#include "wayland_cursor_shape.h"
*/
import "C"

import (
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"gioui.org/io/pointer"
)

// cursorShapeVersion is the cursor-shape-v1 version bound: every shape
// cursorShapes names is in version 1.
const cursorShapeVersion = 1

// cursorShapes names each pointer.Cursor as cursor-shape-v1 does, as CSS
// names cursors. CursorNone has none: it hides the cursor.
var cursorShapes = [...]C.uint32_t{
	pointer.CursorDefault:                  C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_DEFAULT,
	pointer.CursorNone:                     0,
	pointer.CursorText:                     C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_TEXT,
	pointer.CursorVerticalText:             C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_VERTICAL_TEXT,
	pointer.CursorPointer:                  C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_POINTER,
	pointer.CursorCrosshair:                C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_CROSSHAIR,
	pointer.CursorAllScroll:                C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_ALL_SCROLL,
	pointer.CursorColResize:                C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_COL_RESIZE,
	pointer.CursorRowResize:                C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_ROW_RESIZE,
	pointer.CursorGrab:                     C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_GRAB,
	pointer.CursorGrabbing:                 C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_GRABBING,
	pointer.CursorNotAllowed:               C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_NOT_ALLOWED,
	pointer.CursorWait:                     C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_WAIT,
	pointer.CursorProgress:                 C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_PROGRESS,
	pointer.CursorNorthWestResize:          C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_NW_RESIZE,
	pointer.CursorNorthEastResize:          C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_NE_RESIZE,
	pointer.CursorSouthWestResize:          C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_SW_RESIZE,
	pointer.CursorSouthEastResize:          C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_SE_RESIZE,
	pointer.CursorNorthSouthResize:         C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_NS_RESIZE,
	pointer.CursorEastWestResize:           C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_EW_RESIZE,
	pointer.CursorWestResize:               C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_W_RESIZE,
	pointer.CursorEastResize:               C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_E_RESIZE,
	pointer.CursorNorthResize:              C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_N_RESIZE,
	pointer.CursorSouthResize:              C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_S_RESIZE,
	pointer.CursorNorthEastSouthWestResize: C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_NESW_RESIZE,
	pointer.CursorNorthWestSouthEastResize: C.WP_CURSOR_SHAPE_DEVICE_V1_SHAPE_NWSE_RESIZE,
}

// defaultCursorSize is the cursor's size, in logical pixels, when the
// desktop says none: GNOME's, GTK's and libwayland-cursor's default.
const defaultCursorSize = 24

// themeCursorSize is the size the desktop gives its cursor, in logical
// pixels: XCURSOR_SIZE, else GNOME's cursor-size setting (setting, the
// output of gsettings), else defaultCursorSize. GNOME on Wayland
// usually sets no XCURSOR_SIZE.
func themeCursorSize(env string, setting func() string) int {
	if n, ok := cursorSizeOf(env); ok {
		return n
	}
	if setting != nil {
		if n, ok := cursorSizeOf(setting()); ok {
			return n
		}
	}
	return defaultCursorSize
}

// cursorSizeOf reads a size from XCURSOR_SIZE or gsettings ("24",
// "int32 24"); a size out of reason is none.
func cursorSizeOf(s string) (int, bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "int32 "))
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 || n > 512 {
		return 0, false
	}
	return n, true
}

// cursorSizeSetting is GNOME's cursor-size setting, as gsettings prints
// it; a variable for the tests.
var cursorSizeSetting = gnomeCursorSize

var gnomeCursorSize = sync.OnceValue(func() string {
	out, err := exec.Command("gsettings", "get", "org.gnome.desktop.interface", "cursor-size").Output()
	if err != nil {
		return ""
	}
	return string(out)
})

// themeCursor draws a window's cursor from the cursor theme, for a
// compositor without cursor-shape-v1.
type themeCursor struct {
	shm  *C.struct_wl_shm
	name *C.char // XCURSOR_THEME; nil for the default theme
	size int     // logical pixels
	// themes holds the theme loaded for each scale the window was at.
	themes map[int]*C.struct_wl_cursor_theme
	surf   *C.struct_wl_surface
}

func newThemeCursor(d *wlDisplay, themeName, sizeEnv string, scale int) (*themeCursor, error) {
	t := &themeCursor{
		shm:    d.shm,
		size:   themeCursorSize(sizeEnv, cursorSizeSetting),
		themes: make(map[int]*C.struct_wl_cursor_theme),
	}
	if themeName != "" {
		t.name = C.CString(themeName)
	}
	if t.theme(scale) == nil {
		t.destroy()
		return nil, errors.New("wayland: wl_cursor_theme_load failed")
	}
	t.surf = C.wl_compositor_create_surface(d.compositor)
	if t.surf == nil {
		t.destroy()
		return nil, errors.New("wayland: wl_compositor_create_surface failed")
	}
	return t, nil
}

// theme is the theme loaded at scale times the cursor's size, so that
// one buffer pixel is one screen pixel at that scale.
func (t *themeCursor) theme(scale int) *C.struct_wl_cursor_theme {
	if th := t.themes[scale]; th != nil {
		return th
	}
	th := C.wl_cursor_theme_load(t.name, C.int(t.size*scale), t.shm)
	if th == nil {
		return nil
	}
	t.themes[scale] = th
	return th
}

func themeCursorOf(th *C.struct_wl_cursor_theme, c pointer.Cursor) *C.struct_wl_cursor {
	name := C.CString(xCursor[c])
	defer C.free(unsafe.Pointer(name))
	if wc := C.wl_cursor_theme_get_cursor(th, name); wc != nil {
		return wc
	}
	// A theme without the shape: the default cursor.
	def := C.CString(xCursor[pointer.CursorDefault])
	defer C.free(unsafe.Pointer(def))
	return C.wl_cursor_theme_get_cursor(th, def)
}

// set shows c, not CursorNone, as the pointer's cursor, drawn for scale.
// The picture is loaded for scale, shown at buffer scale scale, and its
// tip is given in the surface's coordinates at that same scale.
func (t *themeCursor) set(p *C.struct_wl_pointer, serial C.uint32_t, c pointer.Cursor, scale int) {
	if scale < 1 {
		scale = 1
	}
	th := t.theme(scale)
	if th == nil {
		// The theme lacks that size: the first one loaded, drawn at its
		// own scale.
		for s, loaded := range t.themes {
			scale, th = s, loaded
			break
		}
	}
	if th == nil {
		return
	}
	wc := themeCursorOf(th, c)
	if wc == nil || wc.image_count == 0 {
		return
	}
	img := *wc.images
	buf := C.wl_cursor_image_get_buffer(img)
	if buf == nil {
		return
	}
	hx, hy := cursorHotspot(int(img.hotspot_x), int(img.hotspot_y), scale)
	C.wl_pointer_set_cursor(p, serial, t.surf, C.int32_t(hx), C.int32_t(hy))
	C.wl_surface_set_buffer_scale(t.surf, C.int32_t(scale))
	C.wl_surface_attach(t.surf, buf, 0, 0)
	C.wl_surface_damage(t.surf, 0, 0, C.int32_t(img.width), C.int32_t(img.height))
	C.wl_surface_commit(t.surf)
}

// cursorHotspot is a picture's tip, given in buffer pixels, in the
// coordinates of a surface shown at bufferScale.
func cursorHotspot(x, y, bufferScale int) (int, int) {
	return x / bufferScale, y / bufferScale
}

func (t *themeCursor) destroy() {
	if t.surf != nil {
		C.wl_surface_destroy(t.surf)
		t.surf = nil
	}
	for s, th := range t.themes {
		C.wl_cursor_theme_destroy(th)
		delete(t.themes, s)
	}
	if t.name != nil {
		C.free(unsafe.Pointer(t.name))
		t.name = nil
	}
}

// cursorShapeDevice is the seat pointer's cursor-shape-v1 device, made
// on first use; nil when the compositor offers no cursor-shape-v1.
func (s *wlSeat) cursorShapeDevice() *C.struct_wp_cursor_shape_device_v1 {
	if s.disp.cursorShape == nil || s.pointer == nil {
		return nil
	}
	if s.shapeDev == nil {
		s.shapeDev = C.wp_cursor_shape_manager_v1_get_pointer(s.disp.cursorShape, s.pointer)
	}
	return s.shapeDev
}

// releaseCursorShape lets go of the device, before its pointer goes.
func (s *wlSeat) releaseCursorShape() {
	if s.shapeDev != nil {
		C.wp_cursor_shape_device_v1_destroy(s.shapeDev)
		s.shapeDev = nil
	}
}

func bindCursorShape(reg *C.struct_wl_registry, name C.uint32_t) *C.struct_wp_cursor_shape_manager_v1 {
	return (*C.struct_wp_cursor_shape_manager_v1)(C.wl_registry_bind(reg, name, &C.wp_cursor_shape_manager_v1_interface, cursorShapeVersion))
}

func destroyCursorShape(m *C.struct_wp_cursor_shape_manager_v1) {
	C.wp_cursor_shape_manager_v1_destroy(m)
}

// showCursor shows the window's cursor on p: by name where the
// compositor draws cursors, else from the theme at the window's scale.
func (w *window) showCursor(p *C.struct_wl_pointer, serial C.uint32_t, c pointer.Cursor) {
	if c == pointer.CursorNone {
		C.wl_pointer_set_cursor(p, serial, nil, 0, 0)
		return
	}
	if int(c) >= len(cursorShapes) {
		c = pointer.CursorDefault
	}
	if s := w.disp.seat; s != nil {
		if dev := s.cursorShapeDevice(); dev != nil {
			C.wp_cursor_shape_device_v1_set_shape(dev, serial, cursorShapes[c])
			return
		}
	}
	if w.cursor.theme != nil {
		w.cursor.theme.set(p, serial, c, w.scale)
	}
}
