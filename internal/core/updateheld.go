package core

import (
	"path/filepath"
	"strings"
)

type UpdateHeldWhy int

const (
	UpdateNotHeld UpdateHeldWhy = iota
	UpdateHeldDiskImage
	UpdateHeldFolder
	UpdateHeldUnknown
	UpdateHeldNoAccess
)

type UpdateHeld struct {
	Why UpdateHeldWhy
	App string
}

const UpdateHeldKind = "update-held"

func (h UpdateHeld) Held() bool { return h.Why != UpdateNotHeld }

func (h UpdateHeld) EachStart() bool { return h.Held() && h.Why != UpdateHeldNoAccess }

func (h UpdateHeld) folder() string { return filepath.Base(filepath.Dir(h.App)) }

func (h UpdateHeld) title() string {
	if h.Why == UpdateHeldNoAccess {
		return "Bento can't update itself in " + h.folder()
	}
	return "Bento can't update itself from here"
}

func (h UpdateHeld) body() string {
	const then = " Drag Bento to Applications, then quit and open it from there."
	switch h.Why {
	case UpdateHeldDiskImage:
		return "It's running from the disk image." + then
	case UpdateHeldFolder:
		if h.folder() == "Applications" {
			return "It's running from a temporary copy macOS made. Drag Bento out of Applications and back in, then quit and open it from there."
		}
		return "It's running from " + h.folder() + "." + then
	case UpdateHeldNoAccess:
		return "Your account can't change apps there. Hold Option and drag Bento to the Applications folder in your home folder, then quit and open that copy."
	}
	return "It's running from a temporary copy macOS made." + then
}

func (h UpdateHeld) Sentence() string { return h.title() + ". " + h.body() }

func (h UpdateHeld) Notice(home string) Notice {
	n := Notice{Kind: UpdateHeldKind, Title: h.title(), Body: h.body(), NoNotNow: true}
	if h.App == "" {
		return n
	}
	show := ShowInFinder{Paths: []string{h.App}}
	if h.Why == UpdateHeldNoAccess && home != "" {
		show.Beside = strings.TrimSuffix(home, "/") + "/Applications"
	}
	n.Actions = []NoticeAction{{Label: "Show in Finder", Cmd: show}}
	return n
}

type UpdateHeldSaid struct{ Version string }

func (UpdateHeldSaid) isCommand() {}
