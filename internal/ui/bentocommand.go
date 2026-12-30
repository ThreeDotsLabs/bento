package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) SetBentoCommand(read func(then func(core.BentoCommand))) { u.bentoCommand = read }

func (u *UI) InstallBentoCommandFromMenu() {
	u.CountAction(keymap.InstallBentoCommand, analytics.Menu)
	u.askBentoCommand()
}

func (u *UI) askBentoCommand() {
	if u.bentoCommand == nil {
		u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "Nothing to install here", Body: "On Linux bento's package puts the bento command on the PATH.", Info: true}})
		return
	}
	u.bentoCommand(func(c core.BentoCommand) {
		if title, body, ok := c.Said(); ok {
			u.sink.Push(core.AddNotice{Notice: core.Notice{Title: title, Body: body, Info: c.State == core.BentoCommandHere, NoNotNow: true}})
			return
		}
		u.commandFound = &c
	})
}

func (u *UI) pollBentoCommand() {
	if u.commandFound == nil || u.Modal() != "" {
		return
	}
	c := *u.commandFound
	u.commandFound = nil
	u.OpenConfirm(u.bentoCommandSheet(c))
}

func (u *UI) bentoCommandSheet(c core.BentoCommand) uiview.ConfirmSpec {
	if c.State == core.BentoCommandByHand {
		return uiview.ConfirmSpec{
			Title:   "Run this line to install the bento command",
			Message: "bento can't write to the folders on your PATH, and it never asks for your password. The line adds a link to this app; the command stays until you delete the link.",
			Rows:    []uiview.ConfirmRow{{Id: "line", Kind: "Run", Lines: []string{c.Line}}},
			Action:  "Copy",
			Safe:    true,
			Do:      func() { u.SetPendingCopy(c.Line) },
		}
	}
	return uiview.ConfirmSpec{
		Title:   "Install the bento command?",
		Message: "Type bento and a folder in a terminal, and the folder opens here. The command stays until you delete the link.",
		Rows: []uiview.ConfirmRow{
			{Id: "link", Kind: "Adds", Lines: []string{c.Link}},
			{Id: "program", Kind: "A link to", Lines: []string{c.Program}},
		},
		Action: "Install",
		Safe:   true,
		Cmd:    core.InstallBentoCommand{Link: c.Link},
	}
}
