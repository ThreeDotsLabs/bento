package notify

import (
	"errors"
	"strings"
)

var ErrDenied = errors.New("notifications are turned off for bento in System Settings")

var ErrNoBundle = errors.New("a build run outside Bento.app can't show system notifications")

var ErrNotAsked = errors.New("macOS hasn't been asked to allow bento's notifications")

type RefusedError struct{ Why string }

func (e *RefusedError) Error() string { return "macOS refused bento's notifications" + Because(e.Why) }

func Because(why string) string {
	why = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(why), "."))
	if why == "" {
		return ""
	}
	return ": " + why
}

type Permission int

const (
	PermissionNone Permission = iota
	PermissionPending
	PermissionNotAsked
	PermissionGranted
	PermissionDenied
	PermissionNotNeeded
	PermissionRefused
)

type Asker interface {
	Permission() Permission
	Ask()
}

func PermissionOf(t Toaster) Permission {
	if a, ok := t.(Asker); ok {
		return a.Permission()
	}
	return PermissionNone
}

type Way int

const (
	WayNone Way = iota
	WayCenter
	WayDenied
	WayRefused
	WayNotAsked
)

func WayFor(bundled bool, p Permission) Way {
	if !bundled {
		return WayNone
	}
	switch p {
	case PermissionGranted, PermissionPending, PermissionNotNeeded:
		return WayCenter
	case PermissionNotAsked:
		return WayNotAsked
	case PermissionDenied:
		return WayDenied
	case PermissionRefused:
		return WayRefused
	}
	return WayNone
}

func (w Way) Err(why string) error {
	switch w {
	case WayCenter:
		return nil
	case WayDenied:
		return ErrDenied
	case WayRefused:
		return &RefusedError{Why: why}
	case WayNotAsked:
		return ErrNotAsked
	}
	return ErrNoBundle
}
