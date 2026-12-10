package usage

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *Usage) opencodeAccountRows(ag core.Agent) []AccountRow {
	inUse := core.ProviderOf(ag.Model)
	order := []core.Provider{}
	if inUse != "" {
		order = append(order, inUse)
	}
	for _, p := range core.Providers {
		if p != inUse {
			order = append(order, p)
		}
	}
	sandboxed := u.State().RunsSandboxed(ag.PaneID)
	_, wt, _, _ := u.State().Pane(ag.PaneID)
	onRemEnv := wt.RemEnv != ""
	sandboxed = sandboxed || onRemEnv
	var rows []AccountRow
	for _, p := range order {
		cur, _, hasCur := u.State().ProviderAccountFor(ag.PaneID, p)
		heading := p.Display() + " models"
		if p == inUse {
			_, model, _ := strings.Cut(ag.Model, "/")
			heading += " · " + model + " in use"
		}
		first := true
		add := func(r AccountRow) {
			if first {
				r.heading, first = heading, false
			}
			r.provider = p
			rows = append(rows, r)
		}
		for _, a := range u.State().SwitchProviderAccounts(ag.PaneID, p) {
			r := AccountRow{Acc: a, Current: hasCur && a.ID == cur.ID}
			switch {
			case r.Current:
				r.Off = true
			case hasCur && !onRemEnv:
				r.Hint = "Move here · next request"
			default:
				r.Hint, r.Restart = "Move here · its conversation resumes", true
			}
			if !r.Current && u.accountSpent(a) {
				r.note, r.noteInk = u.spentNote(a), theme.Danger
			}
			add(r)
		}
		own := AccountRow{Acc: core.Account{ID: opencodeOwnRow(p), Name: core.OpencodeOwnSignInName}, Current: !hasCur, tag: "signed in in OpenCode", noMeter: true}
		own.note, own.noteInk = "bento doesn't count it", theme.TextDim
		if sandboxed {
			own.Current, own.Off, own.tag = false, true, "on the Mac only"
			own.note = "in a sandbox, bento's accounts"
			if onRemEnv {
				own.note = "on a remote environment, bento's accounts"
			}
		} else if own.Current {
			own.Off = true
		} else {
			own.Hint, own.Restart = "Move here · its conversation resumes", true
		}
		add(own)
	}
	return rows
}

func opencodeOwnRow(p core.Provider) core.ID { return core.OpencodeOwnSignIn + ":" + core.ID(p) }

func opencodeRowAccount(id core.ID) core.ID {
	if strings.HasPrefix(string(id), string(core.OpencodeOwnSignIn)+":") {
		return core.OpencodeOwnSignIn
	}
	return id
}
