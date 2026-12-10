package app

import (
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forward"
)

func (a *App) forwardsGo(now time.Time, old core.Pane, to core.ID) {
	moved := core.MovedForwards(old)
	if len(moved) == 0 || to == "" {
		return
	}
	sp, wt, p, ok := a.State.Pane(to)
	if !ok || !a.State.WorktreePlace(wt).ForwardsFrom(sp.Sandbox.Type, p) {
		return
	}
	ports := map[int]bool{}
	for _, f := range moved {
		if f.Stopped {
			a.apply(now, core.StopPortForward{PaneID: to, Port: f.Port})
			continue
		}
		a.apply(now, core.SavePortForward{PaneID: to, Port: f.Port, Address: f.Address, MacPort: f.MacPort})
		ports[f.Port] = true
	}
	if len(ports) == 0 {
		return
	}
	a.forwardsState().moved[to] = ports
	if pf, _ := a.forwardsOf(to); pf != nil {
		pf.restored = false
		a.reconcileForwards(to)
	}
}

func (a *App) callerWentOn(now time.Time, run *continueRun) {
	_, _, was, _ := a.State.Pane(run.caller)
	a.callerWent(now, run.caller, run.pc.Moves)
	if run.pc.Moves {
		a.forwardsGo(now, was, run.pane)
	}
}

func (a *App) movedForwardFailed(pane core.ID, f core.PortForward) {
	if !a.forwardsState().moved[pane][f.Port] {
		return
	}
	a.movedForwardBalloon(a.now(), pane, f.Port, f.Address, f.MacPort)
}

func (a *App) movedForwardBalloon(now time.Time, pane core.ID, port int, address string, macPort int) {
	r := a.forwardRow(pane, port)
	why := "bento couldn't open it on This Mac and got no reason. Try Again opens it once more"
	if r.Cant != nil {
		why = forward.CantWords(*r.Cant, a.forwardHolderWords(r))
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Title: "Port " + strconv.Itoa(port) + " of " + a.tabTitleOfPane(pane) + " isn't forwarded after the move",
		Body:  why + ".",
		Actions: []core.NoticeAction{{Label: "Try Again", Cmd: core.ForwardAgain{
			PaneID: pane, Port: port, Address: address, MacPort: macPort}}},
	}})
}

func (a *App) forwardAgain(now time.Time, ev core.ForwardAgainRequested) {
	if r := a.ForwardPort(ev.PaneID, ev.Port, ev.Address, ev.MacPort); r.State == forward.Cant {
		a.movedForwardBalloon(now, ev.PaneID, ev.Port, ev.Address, ev.MacPort)
	}
}
