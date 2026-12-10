package settingsview

import (
	"slices"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) pageModels(a core.Account) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		p := &u.Settings.acc
		f := &p.page
		codex := a.Agent.Name() == string(core.AgentCodex)
		if p.pageFor != a.ID || !f.editing(gtx) && !sameNames(f.was, a.Gateway) {
			f.set(a.Gateway, codex)
			p.pageFor, p.pageErr = a.ID, ""
		}
		ask := core.ModelsAsk{URL: a.Gateway.URL, Account: a}
		dims := u.modelRows(gtx, f, "account-page-model", ask, codex, false)
		picked := f.add.Picked
		for i := range f.rows {
			picked = picked || f.rows[i].Picked
		}
		var listed []core.GatewayModel
		if u.AccountsSrc() != nil {
			listed = u.AccountsSrc().ModelsOf(ask).Models
		}
		g := f.gateway(a.Gateway.URL, codex, listed, a.Gateway)
		if (picked || !f.editing(gtx)) && !sameNames(g, f.was) {
			u.savePageModels(a, g)
		}
		if p.pageErr == "" {
			return dims
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(layout.Context) layout.Dimensions { return dims }),
			layout.Rigid(u.Area("account-page-models-error", u.detailNoteInk(p.pageErr, uiview.SbAmber()))),
		)
	}
}

func (f *modelForm) editing(gtx layout.Context) bool {
	if gtx.Source.Focused(&f.add.Ed) {
		return true
	}
	for i := range f.rows {
		if gtx.Source.Focused(&f.rows[i].Ed) {
			return true
		}
	}
	return false
}

func sameNames(a, b core.Gateway) bool {
	ids := func(ms []core.GatewayPick) []string {
		var out []string
		for _, m := range ms {
			out = append(out, m.ID)
		}
		return out
	}
	return a.Fable == b.Fable && a.Opus == b.Opus && a.Sonnet == b.Sonnet && a.Haiku == b.Haiku && a.Model == b.Model &&
		slices.Equal(ids(a.Models), ids(b.Models))
}

func (u *SettingsView) savePageModels(was core.Account, g core.Gateway) {
	p := &u.Settings.acc
	a := was
	a.Gateway = g
	p.page.was = g
	if err := u.State().ValidateAccount(a); err != nil && !a.Project() {
		p.pageErr = err.Error()
		return
	}
	p.pageErr = ""
	words := "Saved: " + a.Name + "'s models."
	if n := len(u.State().AgentsOn(was.ID)); n > 0 {
		words += " Agents already running keep theirs until they start again."
	}
	if a.Project() {
		if u.AccountsSrc() == nil {
			return
		}
		undo, err := u.AccountsSrc().WriteSpaceAccount(u.Now(), was, a, !a.Mine)
		if err != nil {
			p.pageErr = err.Error()
			return
		}
		u.keepAccountStep(words, undo, was.ID)
		return
	}
	u.Sink().Push(core.UpdateAccount{Account: a})
	if u.AccountsSrc() != nil {
		u.AccountsSrc().AccountChanged(a.ID)
	}
	u.keepAccountStep(words, []core.Command{core.UpdateAccount{Account: was}}, a.ID)
}
