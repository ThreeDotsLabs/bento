// SPDX-License-Identifier: Unlicense OR MIT

//go:build ((linux && !android) || freebsd || openbsd) && !nox11

// bento: X11's input method (BENTO.md, Input methods on Linux). Xlib's
// calls that take a variable list or a callback, which cgo can't make.

#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <locale.h>
#include <langinfo.h>
#include <X11/Xlib.h>
#include <X11/Xutil.h>
#include "_cgo_export.h"

// gio_x11_open_im opens the input method XMODIFIERS names, under a
// UTF-8 locale: the user's when it is one, else C.UTF-8 or
// en_US.UTF-8, so that the text of the preedit callbacks is UTF-8
// whatever LANG says. Xlib keeps the locale with the input method;
// the process gets its own back.
XIM gio_x11_open_im(Display *dpy) {
	static const char *locales[] = {"", "C.UTF-8", "en_US.UTF-8"};
	XIM im = NULL;
	char *old = setlocale(LC_CTYPE, NULL);
	if (old != NULL) {
		old = strdup(old);
	}
	for (size_t i = 0; i < sizeof(locales) / sizeof(locales[0]) && im == NULL; i++) {
		if (setlocale(LC_CTYPE, locales[i]) == NULL) {
			continue;
		}
		if (strcmp(nl_langinfo(CODESET), "UTF-8") != 0 || !XSupportsLocale()) {
			continue;
		}
		if (XSetLocaleModifiers("") == NULL) {
			continue;
		}
		im = XOpenIM(dpy, NULL, NULL, NULL);
	}
	if (old != NULL) {
		setlocale(LC_CTYPE, old);
		free(old);
	}
	return im;
}

// gio_x11_im_has_style reports whether the input method offers style.
int gio_x11_im_has_style(XIM im, XIMStyle style) {
	XIMStyles *styles = NULL;
	if (XGetIMValues(im, XNQueryInputStyle, &styles, NULL) != NULL || styles == NULL) {
		return 0;
	}
	int found = 0;
	for (int i = 0; i < styles->count_styles; i++) {
		if (styles->supported_styles[i] == style) {
			found = 1;
		}
	}
	XFree(styles);
	return found;
}

// gio_x11_create_ic makes the window's input context. With callbacks
// the server sends the preedit to draw (on-the-spot); without, it
// draws the preedit in a window of its own (root style).
XIC gio_x11_create_ic(XIM im, Window win, int callbacks, uintptr_t handle) {
	XIC ic = NULL;
	if (callbacks) {
		XIMCallback start = {(XPointer)handle, (XIMProc)gio_onXIMPreeditStart};
		XIMCallback done = {(XPointer)handle, (XIMProc)gio_onXIMPreeditDone};
		XIMCallback draw = {(XPointer)handle, (XIMProc)gio_onXIMPreeditDraw};
		XIMCallback caret = {(XPointer)handle, (XIMProc)gio_onXIMPreeditCaret};
		XVaNestedList preedit = XVaCreateNestedList(0,
			XNPreeditStartCallback, &start,
			XNPreeditDoneCallback, &done,
			XNPreeditDrawCallback, &draw,
			XNPreeditCaretCallback, &caret,
			NULL);
		ic = XCreateIC(im,
			XNInputStyle, XIMPreeditCallbacks | XIMStatusNothing,
			XNClientWindow, win,
			XNFocusWindow, win,
			XNPreeditAttributes, preedit,
			NULL);
		XFree(preedit);
	} else {
		ic = XCreateIC(im,
			XNInputStyle, XIMPreeditNothing | XIMStatusNothing,
			XNClientWindow, win,
			XNFocusWindow, win,
			NULL);
	}
	if (ic == NULL) {
		return NULL;
	}
	// The events the method wants to filter, beside the window's own.
	unsigned long filter = 0;
	XWindowAttributes attrs;
	if (XGetICValues(ic, XNFilterEvents, &filter, NULL) == NULL && filter != 0 &&
			XGetWindowAttributes(XDisplayOfIM(im), win, &attrs) != 0) {
		XSelectInput(XDisplayOfIM(im), win, attrs.your_event_mask | filter);
	}
	return ic;
}

// gio_x11_set_spot tells where the caret is, for the method's window.
// It reports whether Xlib took it: the spot belongs to over-the-spot
// input, and an input context of another style may refuse it.
int gio_x11_set_spot(XIC ic, int x, int y) {
	XPoint spot = {(short)x, (short)y};
	XVaNestedList preedit = XVaCreateNestedList(0, XNSpotLocation, &spot, NULL);
	char *failed = XSetICValues(ic, XNPreeditAttributes, preedit, NULL);
	XFree(preedit);
	return failed == NULL;
}

// gio_x11_on_im_destroy asks to be told when the input method's
// server goes away.
void gio_x11_on_im_destroy(XIM im, uintptr_t handle) {
	XIMCallback destroy = {(XPointer)handle, (XIMProc)gio_onXIMDestroy};
	XSetIMValues(im, XNDestroyCallback, &destroy, NULL);
}

// gio_x11_watch_im_servers asks for the root window's property
// changes, where input method servers sign in (XIM_SERVERS), and
// returns that property's name. Xlib's own XRegisterIMInstantiateCallback
// tells once, and at once when it can open its own input method, so it
// can't wait for a named server.
Atom gio_x11_watch_im_servers(Display *dpy) {
	Window root = XDefaultRootWindow(dpy);
	XWindowAttributes attrs;
	long mask = PropertyChangeMask;
	if (XGetWindowAttributes(dpy, root, &attrs) != 0) {
		mask |= attrs.your_event_mask;
	}
	XSelectInput(dpy, root, mask);
	return XInternAtom(dpy, "XIM_SERVERS", False);
}
