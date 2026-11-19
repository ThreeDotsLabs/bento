package windowview

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *WindowView) gitAskView(ag core.Agent, it askItem) uiview.SlotView {
	ask, ok := u.State().GitAskByID(core.ID(strings.TrimPrefix(it.key, "git:")))
	if !ok {
		return uiview.SlotView{}
	}
	sp, _ := u.State().Space(ask.SpaceID)
	name := kit.CmpOr(ag.Name, "the agent")
	space := kit.CmpOr(sp.Name, "this space")
	id := "git-ask:" + string(ask.ID)
	answer := func(a core.GitAnswer) func() {
		return func() { u.Sink().Push(core.AnswerGit{ID: ask.ID, Answer: a}) }
	}
	line := func(a core.GitAnswer) string { return core.GitAnswerLine(a, name, space, ag.InTurn()) }
	v := uiview.SlotView{Strip: id, Accent: theme.Caution, Icon: u.Icons().Lock, IconInk: theme.Caution, TextID: id + ":row",
		Text: core.GitAskTitle(name, space), Ink: theme.Text, Bold: true, Caution: true,
		Note: uiview.JoinNonEmpty(" · ", uiview.TildeUI(u.Home(), ask.Folder), u.AskedAgo(ask.At), "git is read-only in the main checkout in "+ask.Where),
		Rows: []asksheet.Row{{ID: "command", Kind: "Command", Value: ask.Command, Mono: true}, {ID: "allows", Kind: "Then", Value: line(core.GitAllowSession)}},
	}
	v.Actions = []uiview.StripAction{
		{Id: id + ":session", Label: "Allow Until You Close This Tab", Primary: true, Chord: u.BarChord(), Tip: line(core.GitAllowSession), Do: answer(core.GitAllowSession)},
		{Id: id + ":space", Label: "Always Allow in " + space, Wider: true, Tip: line(core.GitAllowSpace), Do: answer(core.GitAllowSpace)},
		{Id: id + ":dont", Label: "Don't Allow", Tip: line(core.GitDontAllow), Do: answer(core.GitDontAllow)},
		{Id: id + ":dont-again", Label: "Don't Allow Until You Close This Tab", Tip: line(core.GitDontAskAgain), Do: answer(core.GitDontAskAgain)},
	}
	return v
}
