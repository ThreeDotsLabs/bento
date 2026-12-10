package app

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/forward"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type ForwardsConfig struct {
	Mac forward.Mac

	run *forwardsRun
}

const portsEvery = 5 * time.Second

const forwardDialWait = 10 * time.Second

const forwardHalfClosedWait = 10 * time.Second

type forwardOrigin int

const (
	byHand forwardOrigin = iota
	byRule
	byList
)

type openForward struct {
	address string
	macPort int
	ln      io.Closer
	origin  forwardOrigin
}

type paneForwards struct {
	sandbox      string
	remote       bool
	listening    []forward.Listening
	read         bool
	reading      bool
	down         *atomic.Bool
	noTunnel     bool
	published    map[int]int
	publishedAsk bool
	open         map[int]*openForward
	cant         map[int]forward.CantWhy
	tried        map[int]bool
	waits        map[int]bool
	restored     bool
	own          []int
}

type forwardsRun struct {
	mu           sync.Mutex
	panes        map[core.ID]*paneForwards
	readAt       time.Time
	addresses    []forward.Interface
	addressesAt  time.Time
	addressesAsk bool
	holders      map[int]string
	checks       map[macCheckKey]*macCheck
	moved        map[core.ID]map[int]bool
}

type macCheckKey struct {
	address string
	port    int
}

type macCheck struct {
	free, known, asking bool
	at                  time.Time
}

const macCheckEvery = 2 * time.Second

func (a *App) forwardsState() *forwardsRun {
	if a.Forwards.run == nil {
		a.Forwards.run = &forwardsRun{panes: map[core.ID]*paneForwards{}, holders: map[int]string{}, checks: map[macCheckKey]*macCheck{}, moved: map[core.ID]map[int]bool{}}
	}
	return a.Forwards.run
}

type forwardSandbox struct {
	id     string
	remote bool
	dial   func(ctx context.Context, port int) (io.ReadWriteCloser, error)
	list   func(ctx context.Context, withPublished bool) forwardRead
	own    []int
}

type forwardRead struct {
	listening    []forward.Listening
	err          error
	noTunnel     bool
	published    map[int]int
	publishedSet bool
}

func (a *App) forwardSandboxOf(pane core.ID) (forwardSandbox, bool) {
	_, wt, p, ok := a.State.Pane(pane)
	if !ok {
		return forwardSandbox{}, false
	}
	if c, ok := a.sbx.containers[pane]; ok && c.engine != nil && c.id != "" && a.Forwards.Mac != nil {
		eng, id := c.engine, c.id
		return forwardSandbox{
			id:  "docker:" + id,
			own: c.bentoPorts,
			dial: func(ctx context.Context, port int) (io.ReadWriteCloser, error) {
				return eng.ExecPipe(ctx, id, "", []string{sandbox.Helper, forward.TunnelCommand, strconv.Itoa(port)})
			},
			list: func(ctx context.Context, withPublished bool) forwardRead {
				var r forwardRead
				if withPublished {
					if st, err := eng.Inspect(ctx, id); err == nil {
						r.published, r.publishedSet = st.Ports, true
					}
				}
				code, out, err := eng.Exec(ctx, id, "", []string{sandbox.Helper, forward.PortsCommand})
				switch {
				case err != nil:
					r.err = err
				case code != 0:
					r.noTunnel = true
				default:
					r.listening = forward.ParseLines(out)
				}
				return r
			},
		}, true
	}
	if wt.RemEnv == "" || !inRemEnvContainer(p) {
		return forwardSandbox{}, false
	}
	h, known := a.State.RemEnv(wt.RemEnv)
	link := a.RemEnvs.Link
	if !known || link == nil {
		return forwardSandbox{}, false
	}
	term := p.RemEnvTerm
	return forwardSandbox{
		id:     "remenv:" + string(h.ID) + ":" + term,
		remote: true,
		dial: func(ctx context.Context, port int) (io.ReadWriteCloser, error) {
			return link.AttachPort(ctx, h.Name, h.Target, h.Revision, term, uint32(port))
		},
		list: func(ctx context.Context, _ bool) forwardRead {
			api, release, err := a.remEnvAPI(h)
			if err != nil {
				return forwardRead{err: err}
			}
			defer release()
			got, err := api.AgentPorts(ctx, term)
			return forwardRead{listening: got, err: err}
		},
	}, true
}

func inRemEnvContainer(p core.Pane) bool {
	if p.RemEnvTerm == "" || p.RemEnvEnded {
		return false
	}
	return p.Kind == core.PaneAgent || p.Kind == core.PaneShell && p.InSandbox
}

func (a *App) forwardsOf(pane core.ID) (*paneForwards, forwardSandbox) {
	run := a.forwardsState()
	sb, ok := a.forwardSandboxOf(pane)
	run.mu.Lock()
	pf := run.panes[pane]
	run.mu.Unlock()
	if !ok {
		if pf != nil {
			a.endForwards(pane)
		}
		return nil, forwardSandbox{}
	}
	if pf != nil && pf.sandbox != sb.id {
		a.endForwards(pane)
		pf = nil
	}
	if pf == nil {
		pf = &paneForwards{sandbox: sb.id, remote: sb.remote, down: &atomic.Bool{}, open: map[int]*openForward{}, cant: map[int]forward.CantWhy{}, tried: map[int]bool{}, waits: map[int]bool{}, own: slices.Clone(sb.own)}
		run.mu.Lock()
		run.panes[pane] = pf
		run.mu.Unlock()
	}
	return pf, sb
}

func (a *App) endForwards(pane core.ID) {
	run := a.forwardsState()
	run.mu.Lock()
	pf := run.panes[pane]
	delete(run.panes, pane)
	run.mu.Unlock()
	if pf == nil {
		return
	}
	for _, f := range pf.open {
		_ = f.ln.Close()
	}
}

func (a *App) closeAllForwards() {
	run := a.forwardsState()
	run.mu.Lock()
	var panes []core.ID
	for id := range run.panes {
		panes = append(panes, id)
	}
	run.mu.Unlock()
	for _, id := range panes {
		a.endForwards(id)
	}
}

func (a *App) forwardsSandboxUp(pane core.ID) {
	if pf, sb := a.forwardsOf(pane); pf != nil {
		a.reconcileForwards(pane)
		a.readForwards(pane, pf, sb)
	}
}

func (a *App) forwardPanes() []core.ID {
	var out []core.ID
	for id := range a.sbx.containers {
		out = append(out, id)
	}
	if a.RemEnvs.Link != nil {
		for _, sp := range a.State.Spaces {
			for _, wt := range sp.Worktrees {
				if wt.RemEnv == "" {
					continue
				}
				for _, tab := range wt.Tabs {
					for _, p := range tab.Panes {
						if inRemEnvContainer(p) {
							out = append(out, p.ID)
						}
					}
				}
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (a *App) tickForwards(now time.Time) {
	run := a.forwardsState()
	if now.Sub(run.readAt) < portsEvery {
		return
	}
	run.readAt = now
	panes := a.forwardPanes()
	run.mu.Lock()
	var gone []core.ID
	for id := range run.panes {
		if !slices.Contains(panes, id) {
			gone = append(gone, id)
		}
	}
	run.mu.Unlock()
	for _, id := range gone {
		a.endForwards(id)
	}
	for _, id := range panes {
		pf, sb := a.forwardsOf(id)
		if pf == nil {
			continue
		}
		if _, _, p, ok := a.State.Pane(id); ok && p.RemEnvLinkDown || a.paneAsleep(id) {
			pf.down.Store(true)
		}
		a.reconcileForwards(id)
		a.readForwards(id, pf, sb)
	}
}

func (a *App) ReadForwardsNow(pane core.ID) {
	if pf, sb := a.forwardsOf(pane); pf != nil {
		a.readForwards(pane, pf, sb)
	}
}

func (a *App) readForwards(pane core.ID, pf *paneForwards, sb forwardSandbox) {
	if pf.reading {
		return
	}
	pf.reading = true
	withPublished := !pf.publishedAsk
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		r := sb.list(ctx, withPublished)
		cancel()
		a.post(func() { a.forwardsWereRead(pane, sb.id, r) })
	})
}

func (a *App) forwardsWereRead(pane core.ID, sandboxID string, r forwardRead) {
	run := a.forwardsState()
	run.mu.Lock()
	pf := run.panes[pane]
	if pf == nil || pf.sandbox != sandboxID {
		run.mu.Unlock()
		return
	}
	pf.reading = false
	if r.publishedSet {
		pf.published, pf.publishedAsk = r.published, true
	}
	if r.err != nil {
		if pf.remote {
			pf.down.Store(true)
		}
		run.mu.Unlock()
		return
	}
	pf.down.Store(a.paneAsleep(pane))
	pf.read, pf.listening, pf.noTunnel = true, r.listening, r.noTunnel
	run.mu.Unlock()
	a.reconcileForwards(pane)
}

func (a *App) reconcileForwards(pane core.ID) {
	sp, _, p, ok := a.State.Pane(pane)
	pf, sb := a.forwardsOf(pane)
	if !ok || pf == nil {
		return
	}
	if !pf.restored {
		pf.restored = true
		for _, f := range p.Forwards {
			if !f.Stopped && f.MacPort != 0 && pf.open[f.Port] == nil {
				if !a.openForward(pane, pf, sb, f.Port, f.Address, f.MacPort, byHand) {
					a.movedForwardFailed(pane, f)
				}
			}
		}
		delete(a.forwardsState().moved, pane)
	}
	listens := map[int]bool{}
	for _, l := range pf.listening {
		listens[l.Port] = true
	}
	run := a.forwardsState()
	run.mu.Lock()
	for port := range pf.tried {
		if !listens[port] {
			delete(pf.tried, port)
			delete(pf.waits, port)
		}
	}
	for port := range pf.cant {
		if f, _ := p.Forward(port); !listens[port] && pf.open[port] == nil && f.MacPort == 0 {
			delete(pf.cant, port)
		}
	}
	run.mu.Unlock()
	run.mu.Lock()
	for port := range pf.waits {
		if _, listed := sp.ListsPort(port); !listed && !sp.AlwaysForwards(port) {
			delete(pf.waits, port)
			if pf.open[port] == nil {
				delete(pf.cant, port)
			}
		}
	}
	run.mu.Unlock()
	for _, l := range pf.listening {
		_, listed := sp.ListsPort(l.Port)
		rule := sp.AlwaysForwards(l.Port)
		if !listed && !rule {
			continue
		}
		if pf.tried[l.Port] {
			if pf.waits[l.Port] && pf.open[l.Port] == nil && a.waitedPortFree(l.Port) {
				a.openForward(pane, pf, sb, l.Port, forward.Localhost, l.Port, a.forwardOrigin(sp, l.Port))
			}
			continue
		}
		pf.tried[l.Port] = true
		if f, kept := p.Forward(l.Port); kept && (f.Stopped || f.MacPort != 0) {
			continue
		}
		if pf.open[l.Port] != nil {
			continue
		}
		a.openForward(pane, pf, sb, l.Port, forward.Localhost, l.Port, a.forwardOrigin(sp, l.Port))
	}
}

func (a *App) waitedPortFree(port int) bool {
	if a.Forwards.Mac == nil {
		return false
	}
	if _, held := a.forwardHeldBy(forward.Localhost, port, "", 0); held {
		return false
	}
	free, known := a.macFree(forward.Localhost, port)
	return known && free
}

func (a *App) forwardOrigin(sp core.Space, port int) forwardOrigin {
	if sp.AlwaysForwards(port) {
		return byRule
	}
	return byList
}

func (a *App) forwardHeldBy(address string, macPort int, skip core.ID, skipPort int) (core.ID, bool) {
	run := a.forwardsState()
	run.mu.Lock()
	defer run.mu.Unlock()
	for id, pf := range run.panes {
		for port, f := range pf.open {
			if id == skip && port == skipPort {
				continue
			}
			if f.macPort == macPort && forward.Overlap(f.address, address) {
				return id, true
			}
		}
	}
	return "", false
}

func (a *App) forwardFree(address string, macPort int) bool {
	if a.Forwards.Mac == nil {
		return false
	}
	if _, held := a.forwardHeldBy(address, macPort, "", 0); held {
		return false
	}
	return a.Forwards.Mac.Free(address, macPort)
}

func (a *App) openForward(pane core.ID, pf *paneForwards, sb forwardSandbox, port int, address string, macPort int, origin forwardOrigin) bool {
	if address == "" {
		address = forward.Localhost
	}
	run := a.forwardsState()
	cant := func(c forward.CantWhy) bool {
		c.Address, c.MacPort = address, macPort
		run.mu.Lock()
		pf.cant[port] = c
		if origin != byHand && c.Why == forward.Taken {
			pf.waits[port] = true
		} else {
			delete(pf.waits, port)
		}
		run.mu.Unlock()
		return false
	}
	mac := a.Forwards.Mac
	switch {
	case port < 1 || port > forward.MaxPort:
		return cant(forward.CantWhy{Why: forward.BadPort})
	case mac == nil:
		return cant(forward.CantWhy{Why: forward.Failed, Detail: "this bento opens no address of this Mac"})
	case pf.noTunnel:
		return cant(forward.CantWhy{Why: forward.OldSandbox})
	case slices.Contains(pf.own, port):
		return cant(forward.CantWhy{Why: forward.OwnPort, Port: port})
	}
	if why, offer := forward.CheckMacPortNumber(macPort); why != 0 {
		if offer != 0 && !a.forwardFree(address, offer) {
			offer = forward.NearestFree(offer, func(p int) bool { return a.forwardFree(address, p) })
		}
		return cant(forward.CantWhy{Why: why, Offer: offer})
	}
	nearest := func() int {
		return forward.NearestFree(macPort, func(p int) bool { return a.forwardFree(address, p) })
	}
	if holder, held := a.forwardHeldBy(address, macPort, pane, port); held {
		return cant(forward.CantWhy{Why: forward.Taken, ByPane: string(holder), Offer: nearest()})
	}
	down, dial := pf.down, sb.dial
	refused := func() { a.post(func() { a.ownPortRefused(pane, pf, port) }) }
	var opened *openForward
	stopped := func(err error) { a.post(func() { a.forwardStopped(pane, pf, port, opened, err) }) }
	ln, err := mac.Listen(address, macPort, func(c io.ReadWriteCloser) { serveForward(c, down, dial, port, refused) }, stopped)
	if err != nil {
		c := forwardFailed(err)
		var ce forward.CantError
		if errors.As(err, &ce) {
			c.Why, c.Detail = ce.Why, ce.Detail
		}
		if c.Why == forward.Taken {
			c.Offer = nearest()
			a.nameForwardHolder(pane, pf, port, macPort)
		}
		return cant(c)
	}
	run.mu.Lock()
	delete(pf.cant, port)
	delete(pf.waits, port)
	opened = &openForward{address: address, macPort: macPort, ln: ln, origin: origin}
	pf.open[port] = opened
	run.mu.Unlock()
	return true
}

func (a *App) forwardStopped(pane core.ID, pf *paneForwards, port int, f *openForward, err error) {
	run := a.forwardsState()
	run.mu.Lock()
	defer run.mu.Unlock()
	if f == nil || run.panes[pane] != pf || pf.open[port] != f {
		return
	}
	delete(pf.open, port)
	pf.cant[port] = forward.CantWhy{Why: forward.Failed, Address: f.address, MacPort: f.macPort, Detail: "it stopped taking connections: " + errLine(err)}
}

func (a *App) ownPortRefused(pane core.ID, pf *paneForwards, port int) {
	run := a.forwardsState()
	run.mu.Lock()
	if run.panes[pane] != pf {
		run.mu.Unlock()
		return
	}
	if !slices.Contains(pf.own, port) {
		pf.own = append(pf.own, port)
	}
	f := pf.open[port]
	delete(pf.open, port)
	delete(pf.waits, port)
	pf.cant[port] = forward.CantWhy{Why: forward.OwnPort, Port: port}
	if f != nil {
		pf.cant[port] = forward.CantWhy{Why: forward.OwnPort, Port: port, Address: f.address, MacPort: f.macPort}
	}
	run.mu.Unlock()
	if f != nil {
		_ = f.ln.Close()
	}
}

func (a *App) forwardOwnPort(pane core.ID, port int) bool {
	run := a.forwardsState()
	run.mu.Lock()
	defer run.mu.Unlock()
	pf := run.panes[pane]
	return pf != nil && slices.Contains(pf.own, port)
}

func (a *App) nameForwardHolder(pane core.ID, pf *paneForwards, port, macPort int) {
	mac := a.Forwards.Mac
	a.background(func() {
		name := mac.Holder(macPort)
		a.post(func() {
			run := a.forwardsState()
			run.mu.Lock()
			defer run.mu.Unlock()
			run.holders[macPort] = name
			if run.panes[pane] != pf {
				return
			}
			if c, ok := pf.cant[port]; ok && c.Why == forward.Taken && c.MacPort == macPort && c.ByPane == "" {
				c.ByProgram = name
				pf.cant[port] = c
			}
		})
	})
}

func serveForward(c io.ReadWriteCloser, down *atomic.Bool, dial func(context.Context, int) (io.ReadWriteCloser, error), port int, refused func()) {
	defer c.Close()
	if down.Load() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), forwardDialWait)
	far, err := dial(ctx, port)
	cancel()
	if errors.Is(err, forward.ErrOwnPort) {
		refused()
	}
	if err != nil {
		return
	}
	defer far.Close()
	macDone, farDone := make(chan struct{}), make(chan struct{})
	var answered atomic.Int64
	crash.Go("a forward to a sandbox's port", func() {
		_, _ = io.Copy(far, c)
		close(macDone)
	})
	crash.Go("a forward to a sandbox's port", func() {
		_, _ = io.Copy(c, countingReader{far, &answered})
		close(farDone)
	})
	select {
	case <-farDone:
		return
	case <-macDone:
	}
	hw, ok := far.(interface{ CloseWrite() error })
	if !ok || hw.CloseWrite() != nil {
		return
	}
	for {
		was := answered.Load()
		select {
		case <-farDone:
			return
		case <-time.After(forwardHalfClosedWait):
			if answered.Load() == was {
				return
			}
		}
	}
}

type countingReader struct {
	r io.Reader
	n *atomic.Int64
}

func (c countingReader) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n.Add(int64(n))
	return n, err
}

type forwardWho struct {
	by    core.SetBy
	agent string
	on    string
}

func (a *App) handWho(pane core.ID) forwardWho {
	return forwardWho{by: core.SetByYou, on: forward.InPanelOf(a.State.PaneAgentName(pane))}
}

func (a *App) openAddress(pane core.ID, port int) string {
	run := a.forwardsState()
	run.mu.Lock()
	defer run.mu.Unlock()
	if pf := run.panes[pane]; pf != nil {
		if f := pf.open[port]; f != nil {
			return forward.AddressWords(f.address, f.macPort)
		}
	}
	return ""
}

func (a *App) forwardAs(who forwardWho, pane core.ID, port int, do func()) {
	before := a.openAddress(pane, port)
	do()
	after := a.openAddress(pane, port)
	if before == after {
		return
	}
	ch := a.State.ForwardChange(pane, port, before, after)
	if a.changeBy == nil {
		ch.By, ch.Agent, ch.On = who.by, who.agent, who.on
	}
	a.keepChanges(a.now(), a.changeByNow(), []core.SettingsChange{ch})
}

func (a *App) ForwardPort(pane core.ID, port int, address string, macPort int) forward.Row {
	var r forward.Row
	a.forwardAs(a.handWho(pane), pane, port, func() { r = a.forwardPort(pane, port, address, macPort) })
	return r
}

func (a *App) ChangeForwardPort(pane core.ID, port int, address string, macPort int) forward.Row {
	var r forward.Row
	a.forwardAs(a.handWho(pane), pane, port, func() { r = a.changeForwardPort(pane, port, address, macPort) })
	return r
}

func (a *App) StopForward(pane core.ID, port int) {
	a.forwardAs(a.handWho(pane), pane, port, func() { a.stopForward(pane, port) })
}

func (a *App) forwardPort(pane core.ID, port int, address string, macPort int) forward.Row {
	if address == "" {
		address = forward.Localhost
	}
	pf, sb := a.forwardsOf(pane)
	if pf == nil {
		return forward.Row{Port: port, Kind: forward.KindOf("", port), State: forward.Cant,
			Cant: &forward.CantWhy{Why: forward.NoSandbox, Address: address, MacPort: macPort}}
	}
	if old := pf.open[port]; old != nil {
		return a.changeForwardPort(pane, port, address, macPort)
	}
	if a.openForward(pane, pf, sb, port, address, macPort, byHand) {
		a.apply(a.now(), core.SavePortForward{PaneID: pane, Port: port, Address: address, MacPort: macPort})
	}
	return a.forwardRow(pane, port)
}

func (a *App) changeForwardPort(pane core.ID, port int, address string, macPort int) forward.Row {
	if address == "" {
		address = forward.Localhost
	}
	pf, sb := a.forwardsOf(pane)
	if pf == nil {
		return a.forwardPort(pane, port, address, macPort)
	}
	old := pf.open[port]
	if old == nil {
		return a.forwardPort(pane, port, address, macPort)
	}
	run := a.forwardsState()
	if old.address == address && old.macPort == macPort {
		run.mu.Lock()
		delete(pf.cant, port)
		run.mu.Unlock()
		return a.forwardRow(pane, port)
	}
	beside := !(old.macPort == macPort && forward.Overlap(old.address, address))
	if !beside {
		_ = old.ln.Close()
		run.mu.Lock()
		delete(pf.open, port)
		run.mu.Unlock()
	}
	if !a.openForward(pane, pf, sb, port, address, macPort, byHand) {
		if !beside {
			why := pf.cant[port]
			if a.openForward(pane, pf, sb, port, old.address, old.macPort, old.origin) {
				run.mu.Lock()
				pf.cant[port] = why
				run.mu.Unlock()
			}
		}
		return a.forwardRow(pane, port)
	}
	if beside {
		_ = old.ln.Close()
	}
	a.apply(a.now(), core.SavePortForward{PaneID: pane, Port: port, Address: address, MacPort: macPort})
	return a.forwardRow(pane, port)
}

func (a *App) stopForward(pane core.ID, port int) {
	run := a.forwardsState()
	run.mu.Lock()
	var f *openForward
	if pf := run.panes[pane]; pf != nil {
		f = pf.open[port]
		delete(pf.open, port)
		delete(pf.cant, port)
		delete(pf.waits, port)
	}
	run.mu.Unlock()
	if f != nil {
		_ = f.ln.Close()
	}
	if _, _, _, ok := a.State.Pane(pane); ok {
		a.apply(a.now(), core.StopPortForward{PaneID: pane, Port: port})
	}
}

func (a *App) AddForwardRule(pane core.ID, port int) {
	if sp, _, _, ok := a.State.Pane(pane); ok {
		who := a.handWho(pane)
		a.apply(a.now(), core.AddForwardRule{SpaceID: sp.ID, Port: port, By: who.by, On: who.on})
	}
}

func (a *App) RemoveForwardRule(pane core.ID, port int) {
	if sp, _, _, ok := a.State.Pane(pane); ok {
		who := a.handWho(pane)
		a.apply(a.now(), core.RemoveForwardRule{SpaceID: sp.ID, Port: port, By: who.by, On: who.on})
	}
}

func (a *App) forwardRulesChanged(ev core.ForwardRulesChanged) {
	for _, pane := range a.forwardPanes() {
		if psp, _, _, ok := a.State.Pane(pane); !ok || psp.ID != ev.SpaceID {
			continue
		}
		if pf, _ := a.forwardsOf(pane); pf != nil {
			run := a.forwardsState()
			run.mu.Lock()
			for _, port := range ev.Added {
				delete(pf.tried, port)
			}
			run.mu.Unlock()
			a.reconcileForwards(pane)
		}
	}
}

func (a *App) undoForward(ch core.SettingsChange) error {
	pane, port, ok := core.ParseForwardKey(ch.Key)
	if !ok {
		return errors.New(ch.Key + " is no forward")
	}
	if pane == "" {
		if ch.Before == "" {
			return a.Dispatch(a.now(), core.RemoveForwardRule{SpaceID: ch.SpaceID, Port: port})
		}
		return a.Dispatch(a.now(), core.AddForwardRule{SpaceID: ch.SpaceID, Port: port})
	}
	if _, _, _, ok := a.State.Pane(pane); !ok {
		return errors.New("its tab is closed: its forwards ended with it")
	}
	if ch.Before == "" {
		a.forwardAs(forwardWho{}, pane, port, func() { a.stopForward(pane, port) })
		return nil
	}
	address, macPort, ok := forward.ParseAddressWords(ch.Before)
	if !ok {
		return errors.New(ch.Before + " is no address of this Mac")
	}
	var r forward.Row
	a.forwardAs(forwardWho{}, pane, port, func() { r = a.forwardPort(pane, port, address, macPort) })
	if r.Cant != nil && !r.IsForwarded() {
		return errors.New(forward.CantWords(*r.Cant, a.State.PaneAgentWords(core.ID(r.Cant.ByPane))))
	}
	return nil
}

type ForwardSuggestion struct {
	forward.Suggestion
	ByPane    core.ID
	ByProgram string
}

func (a *App) SuggestForward(pane core.ID, port int, address string) ForwardSuggestion {
	if address == "" {
		address = forward.Localhost
	}
	sp, _, _, _ := a.State.Pane(pane)
	s := ForwardSuggestion{Suggestion: forward.Suggest(port, sp.LastForwardOf(port), func(p int) bool { return a.forwardFree(address, p) })}
	if s.Taken == 0 {
		return s
	}
	if holder, held := a.forwardHeldBy(address, s.Taken, "", 0); held {
		s.ByPane = holder
		return s
	}
	s.ByProgram = a.forwardHolderName(s.Taken)
	return s
}

func (a *App) ForwardField(pane core.ID, port int, address string) forward.Suggestion {
	return a.SuggestForward(pane, port, address).Suggestion
}

func (a *App) CheckForwardPort(pane core.ID, port int, address string, macPort int) forward.FieldCheck {
	if address == "" {
		address = forward.Localhost
	}
	mac := a.Forwards.Mac
	if mac == nil {
		return forward.FieldCheck{}
	}
	run := a.forwardsState()
	run.mu.Lock()
	own := false
	if pf := run.panes[pane]; pf != nil {
		if f := pf.open[port]; f != nil && f.macPort == macPort && forward.Overlap(f.address, address) {
			own = true
		}
	}
	run.mu.Unlock()
	if own {
		return forward.FieldCheck{Free: true}
	}
	if holder, held := a.forwardHeldBy(address, macPort, pane, port); held {
		return forward.FieldCheck{Holder: a.State.PaneAgentWords(holder)}
	}
	free, known := a.macFree(address, macPort)
	switch {
	case !known:
		return forward.FieldCheck{Unknown: true}
	case free:
		return forward.FieldCheck{Free: true}
	}
	return forward.FieldCheck{ByProgram: a.forwardHolderName(macPort)}
}

func (a *App) macFree(address string, macPort int) (free, known bool) {
	run := a.forwardsState()
	mac := a.Forwards.Mac
	now := a.now()
	run.mu.Lock()
	defer run.mu.Unlock()
	k := macCheckKey{address, macPort}
	c := run.checks[k]
	if c == nil {
		c = &macCheck{}
		run.checks[k] = c
	}
	if !c.asking && (c.at.IsZero() || now.Sub(c.at) >= macCheckEvery) {
		c.asking, c.at = true, now
		a.background(func() {
			got := mac.Free(address, macPort)
			a.post(func() {
				run.mu.Lock()
				c.free, c.known, c.asking = got, true, false
				run.mu.Unlock()
			})
		})
	}
	return c.free, c.known
}

func (a *App) forwardHolderName(macPort int) string {
	run := a.forwardsState()
	run.mu.Lock()
	name, asked := run.holders[macPort]
	if !asked {
		run.holders[macPort] = ""
	}
	run.mu.Unlock()
	if mac := a.Forwards.Mac; !asked && mac != nil {
		a.background(func() {
			name := mac.Holder(macPort)
			a.post(func() {
				run.mu.Lock()
				run.holders[macPort] = name
				run.mu.Unlock()
			})
		})
	}
	return name
}

func (a *App) OpenForward(pane core.ID, port int) {
	if r, ok := a.PaneForwards(pane).Row(port); ok && r.IsForwarded() {
		a.OpenURL(forward.URL(r.Address, r.MacPort))
	}
}

const forwardAddressesEvery = 10 * time.Second

func (a *App) ForwardAddresses() []forward.Interface {
	run := a.forwardsState()
	run.mu.Lock()
	defer run.mu.Unlock()
	mac := a.Forwards.Mac
	if now := a.now(); mac != nil && !run.addressesAsk && (run.addressesAt.IsZero() || now.Sub(run.addressesAt) >= forwardAddressesEvery) {
		run.addressesAsk = true
		a.background(func() {
			got := mac.Addresses()
			a.post(func() {
				run.mu.Lock()
				run.addresses, run.addressesAt, run.addressesAsk = got, a.now(), false
				run.mu.Unlock()
			})
		})
	}
	return slices.Clone(run.addresses)
}

func (a *App) paneAsleep(pane core.ID) bool {
	ag, ok := a.State.AgentForPane(pane)
	return ok && ag.Asleep
}

func asleepForwards(sp core.Space, p core.Pane) forward.View {
	var rows []forward.Row
	for _, f := range p.Forwards {
		if f.Stopped || f.MacPort == 0 {
			continue
		}
		r := forward.Row{Port: f.Port, Kind: forward.KindOf("", f.Port), State: forward.Asleep, Address: f.Address, MacPort: f.MacPort, Hand: true, Rule: sp.AlwaysForwards(f.Port)}
		if r.Address == "" {
			r.Address = forward.Localhost
		}
		if lp, listed := sp.ListsPort(f.Port); listed {
			r.Listed, r.Name = true, lp.Name
		}
		rows = append(rows, r)
	}
	if len(rows) == 0 && !p.Sandbox.Type.Containers() {
		return forward.View{}
	}
	slices.SortFunc(rows, func(x, y forward.Row) int { return x.Port - y.Port })
	return forward.View{Available: true, Asleep: true, Read: true, Rows: rows}
}

func (a *App) forwardRow(pane core.ID, port int) forward.Row {
	if r, ok := a.PaneForwards(pane).Row(port); ok {
		return r
	}
	return forward.Row{Port: port, Kind: forward.KindOf("", port), State: forward.NotForwarded}
}

func (a *App) PaneForwards(pane core.ID) forward.View {
	sp, _, p, ok := a.State.Pane(pane)
	if !ok {
		return forward.View{}
	}
	run := a.forwardsState()
	run.mu.Lock()
	defer run.mu.Unlock()
	pf := run.panes[pane]
	asleep := a.paneAsleep(pane)
	if pf == nil {
		_, has := a.forwardSandboxOf(pane)
		if !has && asleep {
			return asleepForwards(sp, p)
		}
		return forward.View{Available: has}
	}
	v := forward.View{Available: true, Remote: pf.remote, Read: pf.read, LinkDown: pf.remote && (pf.down.Load() || p.RemEnvLinkDown), Asleep: asleep}
	programs := map[int]string{}
	listens := map[int]bool{}
	var ports []int
	add := func(port int) {
		if !slices.Contains(ports, port) {
			ports = append(ports, port)
		}
	}
	for _, l := range pf.listening {
		programs[l.Port], listens[l.Port] = l.Program, true
		add(l.Port)
	}
	for port := range pf.open {
		add(port)
	}
	for port := range pf.cant {
		add(port)
	}
	for port := range pf.published {
		add(port)
	}
	for _, port := range ports {
		r := forward.Row{Port: port, Program: programs[port], Kind: forward.KindOf(programs[port], port), Listens: listens[port], State: forward.NotForwarded}
		if lp, listed := sp.ListsPort(port); listed {
			r.Listed, r.Name = true, lp.Name
		}
		r.Rule = sp.AlwaysForwards(port)
		kept, _ := p.Forward(port)
		r.Hand = kept.MacPort != 0
		if c, has := pf.cant[port]; has {
			r.Cant = &c
			r.Waits = pf.waits[port] && pf.open[port] == nil
			r.Restore = pf.open[port] == nil && kept.MacPort != 0 && kept.MacPort == c.MacPort && forward.Overlap(kept.Address, c.Address)
		}
		switch f, mac := pf.open[port], pf.published[port]; {
		case f != nil:
			r.Address, r.MacPort, r.Hand = f.address, f.macPort, f.origin == byHand
			switch {
			case v.Asleep:
				r.State = forward.Asleep
			case v.LinkDown:
				r.State = forward.LinkDown
			case pf.read && !listens[port]:
				r.State = forward.NothingListens
			default:
				r.State = forward.Forwarded
			}
		case mac > 0:
			r.State, r.Address, r.MacPort = forward.Published, "127.0.0.1", mac
		case r.Cant != nil:
			r.State = forward.Cant
		case kept.Stopped && (r.Listed || r.Rule):
			r.State = forward.Stopped
		}
		v.Rows = append(v.Rows, r)
	}
	slices.SortFunc(v.Rows, func(x, y forward.Row) int {
		if x.IsForwarded() != y.IsForwarded() {
			if x.IsForwarded() {
				return -1
			}
			return 1
		}
		return x.Port - y.Port
	})
	return v
}

func forwardFailed(err error) forward.CantWhy {
	return forward.CantWhy{Why: forward.Failed, Detail: errLine(err)}
}
