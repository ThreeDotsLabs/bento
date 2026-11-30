package app

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) opencodeAccounts(paneID core.ID) []core.Account {
	var out []core.Account
	for _, p := range core.Providers {
		out = append(out, a.State.SwitchProviderAccounts(paneID, p)...)
	}
	return out
}

func (a *App) opencodeMoveRow(row core.ApprovalItem, ag core.Agent, p map[string]string) (core.ApprovalItem, error) {
	ref := strings.TrimSpace(p["account"])
	prov := core.Provider(strings.ToLower(strings.TrimSpace(p["provider"])))
	var to core.Account
	if ref == string(core.OpencodeOwnSignIn) || strings.EqualFold(ref, core.OpencodeOwnSignInName) {
		if prov.Agent() == "" {
			return row, fmt.Errorf("which provider's models go to %s: provider anthropic or openai", core.OpencodeOwnSignInName)
		}
		if a.State.RunsSandboxed(ag.PaneID) {
			return row, fmt.Errorf("%s", core.OwnSignInSandboxed)
		}
		to = core.Account{ID: core.OpencodeOwnSignIn, Name: core.OpencodeOwnSignInName}
	} else {
		found := false
		for _, acc := range a.opencodeAccounts(ag.PaneID) {
			if string(acc.ID) == ref || strings.EqualFold(acc.Name, ref) {
				to, found = acc, true
				break
			}
		}
		if !found {
			return row, fmt.Errorf("no account %q for %s: an API key or a gateway of Anthropic or OpenAI (see list_accounts)", ref, ag.Name)
		}
		prov = to.Provider()
	}
	cur, _, ok := a.State.ProviderAccountFor(ag.PaneID, prov)
	if (ok && cur.ID == to.ID) || (!ok && to.ID == core.OpencodeOwnSignIn) {
		return row, fmt.Errorf("%s runs %s's models on %s already", ag.Name, prov.Display(), to.Name)
	}
	p["agent"], p["account"], p["provider"] = string(ag.ID), string(to.ID), string(prov)
	_, wt := a.whereIs(ag)
	row.Title = "Move " + ag.Name + "'s " + prov.Display() + " models in " + wt.DisplayName() + " to " + to.Name
	how := "moves without a restart"
	if !ok || to.ID == core.OpencodeOwnSignIn {
		how = "restarts with its conversation resumed"
	}
	payer := "paid by " + to.Name
	if to.ID == core.OpencodeOwnSignIn {
		payer = "paid by OpenCode's own sign-in, which bento doesn't count"
	}
	row.Detail = "its " + prov.Display() + " requests are " + payer + " from then on · " + how
	return row, nil
}
