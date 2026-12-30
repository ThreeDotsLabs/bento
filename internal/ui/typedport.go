package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forward"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
)

const noPortsHere = "ports are forwarded only from Docker or a remote environment"

func (u *UI) TypedPort(wt core.Worktree, port int) search.PortReady {
	pane, v, ok := u.paneToForward(wt)
	if !ok {
		return search.PortReady{Why: noPortsHere}
	}
	if why, _ := forward.CheckMacPortNumber(port); why != 0 {
		return search.PortReady{Why: forward.CantWords(forward.CantWhy{Why: why}, "")}
	}
	address, mac := forward.Localhost, port
	row, known := v.Row(port)
	if known && row.IsForwarded() && !row.Dormant() {
		address, mac = row.Address, row.MacPort
	} else {
		if why := forwardsWhyOff(v, row, u.forwardsMachine(pane)); why != "" {
			return search.PortReady{Why: why}
		}
		if at := u.forwardSrc.CheckForwardPort(pane, port, address, mac); !at.Unknown && !at.Free {
			cant := forward.CantWhy{Why: forward.Taken, Address: address, MacPort: mac, ByProgram: at.ByProgram}
			if at.Holder != "" {
				cant.ByPane = string(pane)
			}
			return search.PortReady{Why: forward.CantWords(cant, at.Holder)}
		}
	}
	return search.PortReady{At: forward.AddressWords(address, mac), Cmd: core.ForwardTyped{PaneID: pane, Port: port, Address: address, MacPort: mac}}
}

func (u *UI) paneToForward(wt core.Worktree) (core.ID, forward.View, bool) {
	available := func(p *core.Pane) (forward.View, bool) {
		v, place := u.forwardsOf(*p)
		return v, place == forwardsDocker
	}
	if tab, ok := u.state.ActiveTab(); ok && wt.ID == u.state.ActiveWorktreeID {
		if p := tab.Active(); p.ID != "" {
			if v, ok := available(&p); ok {
				return p.ID, v, true
			}
		}
	}
	for i := range wt.Tabs {
		for j := range wt.Tabs[i].Panes {
			p := &wt.Tabs[i].Panes[j]
			if v, ok := available(p); ok {
				return p.ID, v, true
			}
		}
	}
	return "", forward.View{}, false
}
