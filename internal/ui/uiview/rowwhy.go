package uiview

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

const (
	NoSpaceWhy       = "No space is open: add one with New Space…"
	DefaultSizeShort = "At its default size"
	NotIdleWhy       = " isn't idle: only an idle agent is marked as unread"
	OneTabWhy        = "No other tab"
)

var AtDefaultSize = map[keymap.Action]string{
	keymap.TerminalZoomReset:  "The terminal's font is at its default size",
	keymap.DiffZoomReset:      "The diff's font is at its default size",
	keymap.EditorZoomReset:    "The editor's font is at its default size",
	keymap.ZoomInterfaceReset: "The interface is at its default size",
	keymap.OverviewZoomReset:  "The Overview is at its default size",
}

func DefaultSizeWhy(s *core.State, a keymap.Action) string {
	set, o := &s.Settings, &s.Overview
	stands := false
	switch a {
	case keymap.TerminalZoomReset:
		stands = set.TerminalFontSize == 0
	case keymap.DiffZoomReset:
		stands = set.DiffFontSize == 0
	case keymap.EditorZoomReset:
		stands = set.Editor.FontSize == 0
	case keymap.ZoomInterfaceReset:
		stands = set.InterfaceZoom == 0 || set.InterfaceZoom == 100
	case keymap.OverviewZoomReset:
		stands = o.Zoom == 0 && !o.Fit
	}
	if stands {
		return AtDefaultSize[a]
	}
	return ""
}

func ResetSizeHint(s *core.State, a keymap.Action, key string) (hint string, off bool) {
	if DefaultSizeWhy(s, a) != "" {
		return DefaultSizeShort, true
	}
	return key, false
}

type Named struct{ In, First string }

var ConciergeNamed = Named{In: "the Concierge", First: "The Concierge"}

func NameOfTab(tab core.Tab) Named {
	switch {
	case tab.Title == "":
		return Named{In: "this tab", First: "This tab"}
	case !tab.Renamed && strings.Trim(tab.Title, "0123456789") == "":
		return Named{In: "tab " + tab.Title, First: "Tab " + tab.Title}
	}
	return Named{In: tab.Title, First: tab.Title}
}

func FirstTabWhy(tab core.Tab, idx int) string {
	if idx > 0 {
		return ""
	}
	return NameOfTab(tab).First + " is the first tab"
}

func LastTabWhy(tab core.Tab, idx, n int) string {
	if idx < n-1 {
		return ""
	}
	return NameOfTab(tab).First + " is the last tab"
}
