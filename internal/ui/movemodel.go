package ui

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) moveModelRow(spec *uiview.ConfirmSpec, pane, remEnv core.ID, to string) {
	model, r, ok := u.state.MoveModelReach(pane, remEnv, u.paneKeyed(pane))
	if !ok || r.Runs {
		return
	}
	id := modelID(model)
	row := uiview.ConfirmRow{Id: "move-model", Kind: "Model", Warn: true, Prose: true}
	wait := ""
	switch {
	case r.SignIn:
		row.Name = id + " needs OpenCode signed in on " + to
		row.What = "it runs on your OpenCode account, and " + to + " has no sign-in of its own yet"
		row.Link, row.LinkDo = "Sign In…", func() { u.sink.Push(r.SignInCmd) }
		wait = "Move waits for OpenCode's sign-in on " + to
	case r.HandOver:
		acc, _ := u.state.Account(r.Account)
		row.Name = id + " needs the key of " + acc.Name + " on " + to
		row.What = "it runs on " + acc.Name + ", and " + to + " doesn't hold its key yet"
		h, _ := u.state.RemEnv(remEnv)
		row.Link, row.LinkDo = "Hand It Over…", func() { u.askHandOver(h, r.Account) }
		wait = "Move waits for the key of " + acc.Name + " on " + to
	case r.Nothing:
		row.Name = id + " doesn't run on " + to
		row.What = r.Why + ". No other model of OpenCode's runs there either"
		wait = "Move waits: no model of OpenCode's runs on " + to
	default:
		row.Name = id + " doesn't run on " + to
		row.What = r.Why + ". It goes on there with a model that runs, and says which"
	}
	spec.Rows = append(spec.Rows, row)
	if wait != "" && !spec.Off {
		spec.Off, spec.None = true, wait
	}
}

func (u *UI) paneKeyed(pane core.ID) []string {
	if ag, ok := u.state.AgentForPane(pane); ok {
		return u.ownKeyed(core.AgentKindOfName(ag.Name))
	}
	return nil
}

func (u *UI) moveModelDrawn(pane, remEnv core.ID) string {
	model, r, ok := u.state.MoveModelReach(pane, remEnv, u.paneKeyed(pane))
	if !ok {
		return ""
	}
	return fmt.Sprint(model, r.Runs, r.SignIn, r.HandOver, r.Account, r.Nothing, r.Why)
}

func modelID(model string) string {
	if _, id, ok := strings.Cut(model, "/"); ok && id != "" {
		return id
	}
	return model
}

func (u *UI) continueModelProblem(f *taskField) string {
	model, r, ok := u.state.MoveModelReach(f.cont.pane, f.remEnv, u.paneKeyed(f.cont.pane))
	if !ok || r.Runs {
		return ""
	}
	h, _ := u.state.RemEnv(f.remEnv)
	id := modelID(model)
	switch {
	case r.SignIn:
		return id + " needs OpenCode signed in on " + h.Name + ": Sign In… on its page, Settings › Remote Environments › " + h.Name + "."
	case r.HandOver:
		acc, _ := u.state.Account(r.Account)
		return id + " needs the key of " + acc.Name + " on " + h.Name + ": Hand It Over… on its page, Settings › Remote Environments › " + h.Name + "."
	case r.Nothing:
		return id + " doesn't run on " + h.Name + ", and no other model of OpenCode's runs there: " + r.Why + "."
	}
	return ""
}
