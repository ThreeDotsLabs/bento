package ui

import (
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

const taskAccountChars = 28

func (u *UI) taskStartAccounts(f *taskField) []core.Account {
	if f.cont != nil || f.kind.Name() == core.AgentOpencode.Name() {
		return nil
	}
	accts := u.state.StartAccounts(f.space, f.kind)
	if len(accts) < 2 {
		return nil
	}
	return accts
}

func (u *UI) taskUsualAccount(f *taskField) (core.Account, bool) {
	if acc, _, ok := u.state.SpaceAccount(f.space, f.kind); ok {
		return acc, true
	}
	return u.state.DefaultAccount(f.kind)
}

func (u *UI) taskPickedAccount(f *taskField) (core.Account, bool) {
	if f.account == "" {
		return core.Account{}, false
	}
	i := slices.IndexFunc(u.taskStartAccounts(f), func(a core.Account) bool { return a.ID == f.account })
	if i < 0 {
		return core.Account{}, false
	}
	acc := u.taskStartAccounts(f)[i]
	if h, ok := u.taskPickedRemEnv(f); ok && h.StartAccountWhy(acc) != "" {
		return core.Account{}, false
	}
	return acc, true
}

func (u *UI) taskAccount(f *taskField) (core.Account, bool) {
	if acc, ok := u.taskPickedAccount(f); ok {
		return acc, true
	}
	return u.taskUsualAccount(f)
}

func (u *UI) taskAccountPick(f *taskField) core.ID {
	acc, ok := u.taskPickedAccount(f)
	if usual, _ := u.taskUsualAccount(f); !ok || acc.ID == usual.ID {
		return ""
	}
	return acc.ID
}

func (u *UI) taskAccountName(f *taskField, acc core.Account) string {
	if h, ok := u.taskPickedRemEnv(f); ok && acc.Way == core.WayTerminal && !acc.SignsInItself() && !h.HoldsKey(acc.ID) {
		return h.RemEnvOwnSignIn()
	}
	return acc.Name
}

func (u *UI) taskAccountChip(f *taskField) string {
	if u.taskStartAccounts(f) == nil {
		return ""
	}
	acc, ok := u.taskAccount(f)
	if !ok {
		return ""
	}
	return cutRunes(u.taskAccountName(f, acc), taskAccountChars)
}

func (u *UI) taskAccountItems(f *taskField) []menus.MenuItem {
	accts := u.taskStartAccounts(f)
	if accts == nil {
		return nil
	}
	usual, _ := u.taskUsualAccount(f)
	now, _ := u.taskAccount(f)
	usualWords := "usual · for new agents"
	if _, _, ok := u.state.SpaceAccount(f.space, f.kind); ok {
		usualWords = "usual · the space's account"
	}
	h, onHost := u.taskPickedRemEnv(f)
	items := []menus.MenuItem{menus.Separator(), {Id: "task-account-head", Label: "Account", Disabled: true}}
	for _, acc := range accts {
		it := menus.MenuItem{Id: "task-account:" + string(acc.ID), Label: u.taskAccountName(f, acc), Hint: u.AccountMenuHint(acc),
			Radio: true, TickSlot: true, Ticked: acc.ID == now.ID}
		if acc.ID == usual.ID {
			it.Line = usualWords
		}
		if why := ""; onHost {
			why = h.StartAccountWhy(acc)
			if why != "" {
				id := h.ID
				it.Faint, it.Line, it.Hint = true, why, ""
				it.Action = func() { u.ClosePopup(); u.sink.Push(core.OpenRemEnv{ID: id}) }
				items = append(items, it)
				continue
			}
		}
		it.Action = func() {
			f.account = acc.ID
			f.focus, f.focusNow = taskFocusAgent, true
		}
		items = append(items, it)
	}
	return items
}

func cutRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func (u *UI) syncTaskGateway(f *taskField) {
	acc, ok := u.taskPickedAccount(f)
	if !ok {
		acc, ok = u.taskUsualAccount(f)
	}
	f.gateway, f.gatewayMore = nil, nil
	if !ok || acc.Kind != core.AccountGateway {
		return
	}
	f.gateway = &acc
	for _, m := range acc.Gateway.Models {
		if core.CheckModel(m.ID) == nil {
			f.gatewayMore = append(f.gatewayMore, core.Model{ID: m.ID, Name: m.ID})
		}
	}
}
