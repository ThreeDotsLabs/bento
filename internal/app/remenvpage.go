package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func (a *App) RemEnvLive(id core.ID) (remenv.Live, bool) {
	l := a.remEnvsState().live[id]
	if l == nil {
		return remenv.Live{}, false
	}
	return *l, true
}

func (a *App) RefreshRemEnv(id core.ID) {
	hr := a.remEnvsState()
	if a.reachKnownDown(id) || hr.live[id] != nil && hr.live[id].Problem != "" && a.now().Sub(hr.fullAt[id]) < readEvery {
		return
	}
	a.readRemEnvFull(id, a.remEnvAPI)
}

func (a *App) refreshRemEnvAsked(id core.ID) { a.readRemEnvFull(id, a.remEnvAPIAsked) }

func (a *App) readRemEnvFull(id core.ID, use func(core.RemEnv) (remenv.API, func(), error)) {
	h, ok := a.State.RemEnv(id)
	if !ok || a.RemEnvs.Link == nil || h.Revision == 0 {
		return
	}
	l := a.remEnvLive(id)
	if l.Reading {
		return
	}
	space := a.now().Sub(l.DiskAt) >= spaceEvery
	l.Reading = true
	type spaceAt struct {
		id  core.ID
		dir string
	}
	var spaces []spaceAt
	for _, sp := range a.State.Spaces {
		if !sp.NoGit && sp.Path != "" {
			spaces = append(spaces, spaceAt{sp.ID, expandHome(a.Files, sp.Path)})
		}
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		got, err := readRemEnv(ctx, use, h, space, a.RemEnvs.MacName)
		if err == nil && len(got.Agents) > 0 {
			got.AgentSpaces = map[string]string{}
			origins := map[string]string{}
			for _, sp := range spaces {
				if u, err := a.remoteURLOf(sp.dir, "origin"); err == nil && u != "" {
					if key := remenv.SameRepository(u); key != "" {
						if _, taken := origins[key]; !taken {
							origins[key] = string(sp.id)
						}
					}
				}
			}
			for _, ag := range got.Agents {
				if id, ok := origins[remenv.SameRepository(ag.Origin)]; ok && ag.Origin != "" {
					got.AgentSpaces[ag.TerminalID] = id
				}
			}
		}
		a.post(func() {
			if errors.Is(err, errReachKnownDown) {
				l.Reading = false
				return
			}
			hr := a.remEnvsState()
			hr.triedAt[id], hr.fullAt[id] = a.now(), a.now()
			came := a.linkRead(id, err)
			if came {
				defer a.measureLinkOnUp(id)
				a.watchWakes.wake(id)
			}
			if err == nil {
				a.noteCaps(id, got.Hello.Capabilities)
				if h, ok := a.State.RemEnv(id); ok && got.Hello.Revision != 0 && got.Hello.Revision == h.Revision && got.Hello.VersionOf() != h.ServerVersion() {
					_ = a.Dispatch(a.now(), core.SetRemEnvSetup{ID: id, Setup: h.Setup, Revision: h.Revision, Version: got.Hello.VersionOf()})
				}
				if h, ok := a.State.RemEnv(id); ok && h.UpdateWhenIdle && got.Stats.Agents == 0 && got.Greyed[remenv.ControlStats] == "" {
					defer a.UpdateRemEnvServer(id)
				}
				defer a.CheckRemEnvUpdates()
			}
			got.Reading, got.At, got.Doing, got.Chore, got.Said = false, a.now(), l.Doing, l.Chore, l.Said
			got.Standing = l.Standing
			got.Loads = l.Loads
			if space {
				got.DiskAt = got.At
			} else {
				got.Disk, got.DiskAt = l.Disk, l.DiskAt
			}
			if err == nil && got.Stats.Cores > 0 {
				got.Loads = remenv.WithLoad(l.Loads, remenv.LoadAt{At: got.At, Load: got.Stats.Load})
			}
			if err == nil {
				got.Pings = remenv.WithPing(l.Pings, got.Answer)
			}
			if err != nil {
				got = *l
				got.Reading = false
				got.Problem, got.ProblemOutput = err.Error(), remenv.OutputOf(err)
				got.Pings = nil
			}
			got.UpdateNot, got.UpdateAgain, got.UpdateSaid = l.UpdateNot, l.UpdateAgain, l.UpdateSaid
			got.Up, got.Down = a.linkSpeeds(id)
			*l = got
			if remenv.LinkFailed(err) {
				a.reachFromReads(id, err)
			}
		})
	})
}

func (a *App) remEnvReadsMissed(id core.ID, err error) {
	l := a.remEnvsState().live[id]
	if h, ok := a.State.RemEnv(id); !ok || l == nil || !remEnvIsRead(h) {
		return
	}
	a.linkRead(id, err)
	l.Problem, l.ProblemOutput = err.Error(), remenv.OutputOf(err)
	l.Pings = nil
	l.Up, l.Down = a.linkSpeeds(id)
}

func (a *App) remEnvReadsBack(id core.ID) {
	h, ok := a.State.RemEnv(id)
	hr := a.remEnvsState()
	if !ok || !remEnvIsRead(h) || a.now().Sub(hr.backAt[id]) < readEvery {
		return
	}
	hr.backAt[id] = a.now()
	delete(hr.fullAt, id)
	a.readRemEnvFull(id, a.remEnvAPI)
}

func (a *App) linkRead(id core.ID, err error) (came bool) {
	hr := a.remEnvsState()
	switch {
	case err != nil && hr.linkUp[id]:
		a.Analytics.CountBy(analytics.Bento, func(u *reportpb.Usage) { u.RemoteEnvironments.LinkDropped++ })
		delete(hr.linkUp, id)
		a.forgetLinkSpeeds(id)
		a.logRemEnvReads(id, "reads failed", err)
	case err == nil && !hr.linkUp[id]:
		hr.linkUp[id] = true
		a.logRemEnvReads(id, "reads back", nil)
		a.movesOnLinkBack(id)
		return true
	}
	return false
}

func (a *App) lightReadRemEnv(id core.ID) {
	h, ok := a.State.RemEnv(id)
	if !ok || a.RemEnvs.Link == nil || h.Revision == 0 {
		return
	}
	l := a.remEnvLive(id)
	hr := a.remEnvsState()
	if l.Reading || hr.lightReading[id] {
		return
	}
	hr.lightReading[id] = true
	stats := l.Greyed[remenv.ControlStats] == ""
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), lightReadFor)
		defer cancel()
		st, answer, err := readRemEnvLight(ctx, a.remEnvAPI, h, stats)
		a.post(func() {
			delete(hr.lightReading, id)
			if hr.live[id] != l || errors.Is(err, errReachKnownDown) {
				return
			}
			hr.triedAt[id] = a.now()
			came := a.linkRead(id, err)
			l.Up, l.Down = a.linkSpeeds(id)
			if err != nil {
				l.Problem, l.ProblemOutput = err.Error(), remenv.OutputOf(err)
				l.Pings = nil
				if remenv.LinkFailed(err) {
					a.reachFromReads(id, err)
				}
				return
			}
			l.At, l.Problem, l.ProblemOutput, l.Answer = a.now(), "", "", answer
			l.Pings = remenv.WithPing(l.Pings, answer)
			if stats {
				l.Stats = st
				if st.Cores > 0 {
					l.Loads = remenv.WithLoad(l.Loads, remenv.LoadAt{At: l.At, Load: st.Load})
				}
			}
			if came {
				a.measureLinkOnUp(id)
			}
		})
	})
}

const lightReadFor = 30 * time.Second

func readRemEnvLight(ctx context.Context, use func(core.RemEnv) (remenv.API, func(), error), h core.RemEnv, stats bool) (remenv.Stats, time.Duration, error) {
	api, release, err := use(h)
	if err != nil {
		return remenv.Stats{}, 0, err
	}
	defer release()
	asked := time.Now()
	if _, err := api.Hello(ctx); err != nil {
		return remenv.Stats{}, 0, err
	}
	answer := time.Since(asked)
	var st remenv.Stats
	if stats {
		which := h.Docker
		if which == "" {
			which = remenv.AnswerAccount
		}
		if st, err = api.Stats(ctx, which); err != nil {
			return remenv.Stats{}, 0, err
		}
	}
	return st, answer, nil
}

func (a *App) RefreshRemEnvPage(id core.ID) {
	if _, ok := a.State.RemEnv(id); !ok {
		return
	}
	a.remEnvLive(id).DiskAt = time.Time{}
	a.refreshRemEnvAsked(id)
}

func readRemEnv(ctx context.Context, use func(core.RemEnv) (remenv.API, func(), error), h core.RemEnv, space bool, self string) (remenv.Live, error) {
	api, release, err := use(h)
	if err != nil {
		return remenv.Live{}, err
	}
	defer release()
	var out remenv.Live
	if out.Hello, err = api.Hello(ctx); err != nil {
		return remenv.Live{}, err
	}
	asked := time.Now()
	if _, err = api.Hello(ctx); err != nil {
		return remenv.Live{}, err
	}
	out.Answer = time.Since(asked)
	if why, ok := remenvapi.Speaks(out.Hello.Majors); !ok {
		return out, errors.New(why)
	}
	out.Greyed = map[string]string{}
	for control, method := range map[string]string{
		remenv.ControlRemoveDocker: remenvv1.RemEnv_RemoveDocker_FullMethodName,
		remenv.ControlTakeBack:     remenvv1.Accounts_ForgetToken_FullMethodName,
		remenv.ControlKeys:         remenvv1.Accounts_PutKey_FullMethodName,
		remenv.ControlListening:    remenvv1.RemEnv_Listening_FullMethodName,
		remenv.ControlStats:        remenvv1.RemEnv_Stats_FullMethodName,
		remenv.ControlDisk:         remenvv1.RemEnv_DiskUse_FullMethodName,
		remenv.ControlAgents:       remenvv1.Agents_List_FullMethodName,
	} {
		if why, lacks := remenvapi.Lacks(out.Hello.Capabilities, method, h.Name); lacks {
			out.Greyed[control] = why
		}
	}
	which := h.Docker
	if which == "" {
		which = remenv.AnswerAccount
	}
	if out.Greyed[remenv.ControlStats] == "" {
		if out.Stats, err = api.Stats(ctx, which); err != nil {
			return remenv.Live{}, err
		}
	}
	if out.Greyed[remenv.ControlListening] == "" {
		if out.Listening, err = api.Listening(ctx); err != nil {
			return remenv.Live{}, err
		}
	}
	if out.Greyed[remenv.ControlAgents] == "" {
		list, err := api.ListAgents(ctx)
		if err != nil {
			return remenv.Live{}, err
		}
		out.Agents = remenv.CheckAgents(list, h.Facts.Home)
		if taken, err := api.TakenBack(ctx); err == nil {
			for _, m := range taken {
				if dev, name, ok := remenv.CheckMac(m.Device, m.Name); ok && len(out.TakenBack) < remenv.MaxListedAgents {
					checked := remenv.TakenMac{Device: dev, Name: remenv.MacWords(name, self)}
					if dev == h.Device {
						checked.Name = self
					}
					if strings.TrimSpace(m.By) != "" {
						checked.By = remenv.MacWords(m.By, self)
					}
					out.TakenBack = append(out.TakenBack, checked)
				}
			}
		}
		for i := range out.Agents {
			ag := &out.Agents[i]
			if ag.StateFrom != "" {
				ag.StateFrom = remenv.MacWords(ag.StateFrom, self)
			}
			if ag.Device == h.Device {
				ag.DeviceName = self
				continue
			}
			if ag.DeviceName != "" {
				ag.DeviceName = remenv.MacWords(ag.DeviceName, self)
			}
		}
	}
	if space && out.Greyed[remenv.ControlDisk] == "" {
		if out.Disk, err = api.DiskUse(ctx, which); err != nil {
			return remenv.Live{}, err
		}
	}
	return out, nil
}

func (a *App) RemoveRemEnvServer(id core.ID) { a.removeRemEnvServer(id, true) }

func (a *App) removeRemEnvServer(id core.ID, update bool) {
	h, ok := a.State.RemEnv(id)
	if !ok || a.RemEnvs.Link == nil || h.Revision == 0 {
		return
	}
	l := a.remEnvLive(id)
	if l.Doing != "" {
		return
	}
	if _, asked := a.remEnvsState().serverAsks[id]; asked {
		return
	}
	if update && remenvapi.NoNewerForRemoval(h.Revision, a.RemEnvCarried(h.Facts.Arch).Revision) {
		st := a.remEnvsState()
		if st.removeAnyway == nil {
			st.removeAnyway = map[core.ID]serverAnyway{}
		}
		st.removeAnyway[id] = serverAnyway{older: h.Revision, why: noNewerServer}
		a.askRemoveServerAnyway(id)
		return
	}
	ctx, cancel := a.beginRemEnvChore(h, "remove-server", "Removing bento's server…", "Removing bento's server from "+h.Name, false, []core.RemEnvChoreStep{
		{Kind: "uninstall", Doing: "Removing bento's server from " + h.Name, Done: "Removed bento's server from " + h.Name, Who: h.Name + " is removing bento's server and what it put there"},
		lookAgain(h.Name),
	}, 0)
	a.choreAgain(id, func() { a.removeRemEnvServer(id, update) })
	link := a.RemEnvs.Link
	copies := a.lastCopiesOn(h)
	exports := a.opencodeExportsOn(h)
	accepted := maps.Clone(a.remEnvsState().serverAccepted[id])
	_ = a.Dispatch(a.now(), core.SetRemEnvServerRemoval{ID: id, Begin: true, At: a.now()})
	held := a.serverHold(id)
	a.background(func() {
		defer cancel()
		defer held.panics()
		if update {
			uctx, ucancel := context.WithTimeout(ctx, updateWithin)
			var err error
			h, err = a.updateBeforeRemoval(uctx, h)
			ucancel()
			if err != nil {
				a.finishServerRemoval(ctx, h, link, err, "")
				return
			}
		}
		a.exportOpencodeLast(ctx, h, exports)
		cctx, stopCopy := idleLimited(ctx, copyIdleFor, fmt.Errorf("no byte came from %s for %d seconds", h.Name, int(copyIdleFor.Seconds())))
		defer stopCopy()
		more, fell, merr := a.machineCopies(cctx, h, copies)
		if merr != nil {
			a.finishServerRemoval(ctx, h, link, fmt.Errorf("couldn't list its agents' folders, so nothing was removed: %w", merr), "")
			return
		}
		all := append(copies, more...)
		known, kerr := a.knownUncopyable(cctx, h, all)
		if kerr != nil {
			a.finishServerRemoval(ctx, h, link, errors.New("bento couldn't look at its agents' conversations ("+said.Of(kerr)+"), so nothing was removed"), "")
			return
		}
		if known = known.without(accepted); len(known.files) > 0 {
			a.post(func() {
				a.serverHoldLeft(id, nil)
				a.dropRemEnvChore(id)
				a.askServerRemoval(h, known, 0, true)
			})
			return
		}
		if err := a.serverRemovalSaved(ctx, id, "", func() string {
			if a.agentsEndingOn(id) == 0 {
				return ""
			}
			return "bento is ending the agents there: the removal goes on"
		}); err != nil {
			a.finishServerRemoval(ctx, h, link, errors.New("bento couldn't save that it removes its server ("+said.Of(err)+"), so no agent was ended and nothing was removed"), "")
			return
		}
		held.join(serverRemovalHold(h.Name))
		actx, acancel := context.WithTimeout(ctx, agentsEndWithin)
		ended, err := a.endAgentsThere(actx, h)
		acancel()
		if ended > 0 || err == nil {
			step := ""
			if ended > 0 {
				step = "ended " + plural(ended, "agent", "agents") + " there"
			}
			past := func() string {
				if ended == 0 && a.remEnvsState().serverPast[id] == "" {
					return ""
				}
				return "the agents there were already ended: the removal goes on"
			}
			if serr := a.serverRemovalSaved(ctx, id, step, past); serr != nil && err == nil {
				err = errors.New("bento couldn't save that it ended the agents there (" + said.Of(serr) + "), so nothing was removed")
			}
		}
		if err != nil {
			a.finishServerRemoval(ctx, h, link, err, "")
			return
		}
		var stay notCopied
		for _, c := range all {
			nc, cerr := a.copyAndLook(cctx, h, c)
			if cause := context.Cause(cctx); cerr != nil && cause != nil && !errors.Is(cause, context.Canceled) {
				cerr = cause
			}
			if cerr != nil {
				err = errors.New("bento couldn't copy its agents' conversations to this Mac (" + said.Of(cerr) + "), so nothing was removed")
				break
			}
			stay.files = append(stay.files, nc.files...)
			stay.why = cmp.Or(stay.why, nc.why)
		}
		stay = stay.without(accepted)
		if err == nil {
			copied := "copied every conversation there to this Mac"
			if len(stay.files) > 0 {
				copied += " but " + plural(len(stay.files), "file", "files")
			}
			if serr := a.serverRemovalSaved(ctx, id, copied, saidPast("")); serr != nil {
				err = errors.New("bento couldn't save that it copied the conversations there (" + said.Of(serr) + "), so nothing was removed")
			}
		}
		if err == nil && len(stay.files) > 0 {
			a.post(func() {
				a.serverHoldLeft(id, nil)
				a.dropRemEnvChore(id)
				a.askServerRemoval(h, stay, ended, false)
			})
			return
		}
		a.finishServerRemoval(ctx, h, link, err, fellBackWords(fell))
	})
}

const (
	updateWithin    = 5 * time.Minute
	uninstallWithin = 2 * time.Minute
)

const noNewerServer = "this bento carries no newer server to update it with"

func fellBackWords(n int) string {
	if n < 0 {
		return ""
	}
	return "the conversations of " + plural(n, "agent", "agents") + " this Mac has records of; the server there couldn't list others"
}

func (a *App) uninstallRemEnvServer(h core.RemEnv) {
	if a.RemEnvs.Link == nil || a.remEnvLive(h.ID).Doing != "" {
		return
	}
	ctx, cancel := a.beginRemEnvChore(h, "remove-server", "Removing bento's server…", "Removing bento's server from "+h.Name, false, []core.RemEnvChoreStep{
		{Kind: "uninstall", Doing: "Removing bento's server from " + h.Name, Done: "Removed bento's server from " + h.Name, Who: h.Name + " is removing bento's server and what it put there"},
		lookAgain(h.Name),
	}, 0)
	link := a.RemEnvs.Link
	if h.ServerRemoval == nil {
		_ = a.Dispatch(a.now(), core.SetRemEnvServerRemoval{ID: h.ID, Begin: true, At: a.now()})
	}
	held, hold := a.serverHold(h.ID), serverRemovalHold(h.Name)
	a.background(func() {
		defer cancel()
		defer held.panics()
		held.join(hold)
		a.finishServerRemoval(ctx, h, link, nil, "")
	})
}

func (a *App) serverRemovalSaved(ctx context.Context, id core.ID, step string, past func() string) error {
	waits := make(chan func() error, 1)
	a.post(func() {
		if a.remEnvsState().serverCancelled[id] {
			waits <- func() error { return errServerRemovalCancelled }
			return
		}
		if why := past(); why != "" {
			a.serverRemovalPast(id, why)
		}
		if err := a.Dispatch(a.now(), core.SetRemEnvServerRemoval{ID: id, Step: step}); err != nil {
			waits <- func() error { return err }
			return
		}
		waits <- a.flushSynced()
	})
	select {
	case wait := <-waits:
		return wait()
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

func saidPast(why string) func() string { return func() string { return why } }

func (a *App) finishServerRemoval(ctx context.Context, h core.RemEnv, link remenv.Link, err error, fell string) {
	id := h.ID
	ctx, cancel := context.WithTimeout(ctx, uninstallWithin)
	defer cancel()
	var left []remenv.Left
	if err == nil {
		if serr := a.serverRemovalSaved(ctx, id, "began the uninstall", func() string {
			if a.remEnvsState().serverPast[id] != "" {
				return ""
			}
			return "the uninstall began: the removal goes on"
		}); serr != nil {
			err = errors.New("bento couldn't save that it removes its server (" + said.Of(serr) + "), so it didn't begin the uninstall")
		}
	}
	if err == nil {
		left, err = link.Uninstall(ctx, h.Name, h.Target, h.Revision)
	}
	var f remenv.Facts
	if err == nil {
		a.choreStep(id, choreLook)
		f, err = link.Look(ctx, h.Name, h.Target, a.now())
	}
	a.post(func() {
		delete(a.remEnvsState().serverAccepted, id)
		if a.remEnvsState().serverCancelled[id] {
			a.serverHoldLeft(id, nil)
		} else {
			a.serverHoldLeft(id, err)
		}
		if a.remEnvsState().serverCancelled[id] {
			_ = a.Dispatch(a.now(), core.SetRemEnvServerRemoval{ID: id, End: true})
			a.dropRemEnvChore(id)
			a.serverRemovalEnded(id, errServerRemovalCancelled)
			return
		}
		l := a.remEnvLive(id)
		body := ""
		if err == nil && len(left) > 0 {
			body = remenv.LeftWords(h.Name, left)
		}
		if fell != "" {
			body = strings.TrimSpace("Copied to this Mac: " + fell + ". " + body)
			a.logRemoval(RemoveLogEntry{
				Kind: "server", Worktree: h.Name, Tool: "bento's server", Who: "you",
				Place: h.Name, Outcome: map[bool]string{true: "removed", false: "failed"}[err == nil],
				Shown: "copied " + fell, Error: said.Of(err),
			})
		}
		_ = a.Dispatch(a.now(), core.SetRemEnvServerRemoval{ID: id, End: true})
		a.endRemEnvChore(id, err, "bento's server on "+h.Name+" is removed", body, "bento's server on "+h.Name+" wasn't removed")
		a.serverRemovalEnded(id, err)
		if err != nil {
			l.Said = remenv.After("bento's server wasn't removed", err)
			return
		}
		l.Problem = ""
		*l = remenv.Live{}
		h, ok := a.State.RemEnv(id)
		if !ok {
			return
		}
		setup := h.Setup
		setup.State = core.SetupLooked
		setup.Steps = nil
		_ = a.Dispatch(a.now(), core.SetRemEnvFacts{ID: id, Facts: f})
		_ = a.Dispatch(a.now(), core.SetRemEnvSetup{ID: id, Setup: setup, NoServer: true})
	})
}

func (a *App) RemoveRemEnvDocker(id core.ID) {
	h, ok := a.State.RemEnv(id)
	if !ok || a.RemEnvs.Link == nil || h.Revision == 0 {
		return
	}
	l := a.remEnvLive(id)
	if l.Doing != "" {
		return
	}
	ctx, cancel := a.beginRemEnvChore(h, "remove-docker", "Removing Docker…", "Removing Docker from "+h.Name, false, []core.RemEnvChoreStep{
		{Kind: "remove", Doing: "Removing Docker from " + h.Name, Done: "Removed Docker from " + h.Name, Who: h.Name + " is removing Docker"},
		lookAgain(h.Name),
	}, 5*time.Minute)
	link := a.RemEnvs.Link
	a.background(func() {
		defer cancel()
		var f remenv.Facts
		api, release, err := a.remEnvAPIAsked(h)
		if err == nil {
			err = api.RemoveDocker(ctx, func(p remenv.Progress) { a.choreSaid(id, p) })
			release()
		}
		if err == nil {
			a.choreStep(id, choreLook)
			f, err = link.Look(ctx, h.Name, h.Target, a.now())
		}
		a.post(func() {
			a.endRemEnvChore(id, err, "Docker is removed from "+h.Name, "", "Docker wasn't removed from "+h.Name)
			if err != nil {
				l.Said = remenv.After("Docker wasn't removed", err)
				return
			}
			_ = a.Dispatch(a.now(), core.SetRemEnvFacts{ID: id, Facts: f})
			setup := h.Setup
			for i := range setup.Steps {
				if setup.Steps[i].ID == core.RemEnvStepDocker {
					setup.Steps[i].State, setup.Steps[i].Detail = core.StepTodo, ""
				}
			}
			if setup.State == core.SetupDone {
				setup.State = core.SetupNotNow
			}
			_ = a.Dispatch(a.now(), core.SetRemEnvSetup{ID: id, Setup: setup})
		})
	})
}

func (a *App) UpdateRemEnvServer(id core.ID) { a.updateRemEnvServer(id, nil) }

func (a *App) updateRemEnvServer(id core.ID, ended func(error)) {
	a.updateRemEnvServerUnder(id, false, ended)
}

func (a *App) updateRemEnvServerUnder(id core.ID, chore bool, ended func(error)) {
	if ended == nil {
		ended = func(error) {}
	}
	h, ok := a.State.RemEnv(id)
	if !ok || a.RemEnvs.Link == nil {
		ended(errors.New("the remote environment is gone"))
		return
	}
	c := a.RemEnvCarried(h.Facts.Arch)
	l := a.remEnvLive(id)
	due, other := remenv.UpdateDue(c, h.Revision, l.Hello)
	if !due {
		ended(fmt.Errorf("bento's server on %s is the one this Mac carries, or newer: nothing to update", h.Name))
		return
	}
	if l.Doing != "" && !chore {
		ended(errors.New("not now: " + strings.TrimSuffix(l.Doing, "…")))
		return
	}
	now := a.now()
	handsOver := slices.Contains(l.Hello.Capabilities, remenvv1.RemEnv_HandOver_FullMethodName)
	run := core.NewRemEnvUpdateRun(id, h.Name, h.Revision, c.Revision, other, l.Stats.Agents, handsOver, now)
	run.SetUsual(a.usualOf(string(id), usualUpdate, now))
	var noticeID core.ID
	if w := a.remEnvWaiting(id); w != nil {
		run.Started, noticeID = w.run.Started, w.noticeID
		if got, ok := a.notice(noticeID); ok {
			n := run.Running()
			n.ID, n.Hidden = noticeID, got.Hidden
			a.apply(now, core.UpdateNotice{Notice: n})
		}
	} else {
		for _, n := range slices.Clone(a.State.Notices) {
			if n.RemEnvID == id && (n.Kind == core.RemEnvUpdateOfferKind || n.Kind == core.RemEnvUpdateKind) {
				a.apply(now, core.DismissNotice{ID: n.ID})
			}
		}
		a.apply(now, core.AddNotice{Notice: run.Running()})
		noticeID = a.State.Notices[len(a.State.Notices)-1].ID
	}
	a.settleRemEnvRuns(now)
	l.UpdateNot, l.UpdateAgain, l.UpdateSaid = "", time.Time{}, ""
	if !chore {
		l.Doing, l.Chore = run.Doing(), run.Live()
	}
	shown := func(n core.Notice) {
		if !chore {
			l.Doing, l.Chore = run.Doing(), run.Live()
		}
		if got, ok := a.notice(noticeID); ok {
			n.ID, n.Hidden = noticeID, got.Hidden
			a.apply(a.now(), core.UpdateNotice{Notice: n})
			a.settleRemEnvRuns(a.now())
		}
	}
	var said struct {
		sync.Mutex
		key string
	}
	progress := func(s remenv.Sent) {
		key := fmt.Sprint(s.Checking, s.SettingUp)
		if s.Total > 0 && !s.Checking && !s.SettingUp {
			key += fmt.Sprint(s.Sent * 100 / s.Total)
		}
		said.Lock()
		same := key == said.key
		said.key = key
		said.Unlock()
		if !same {
			a.post(func() {
				if l.Doing == "" {
					return
				}
				run.Sent(s, a.now())
				shown(run.Running())
			})
		}
	}
	link, from := a.RemEnvs.Link, a.RemEnvs.MacName
	actor := cmp.Or(a.actor, analytics.You)
	under := remenv.ServerUnder(h.Facts, c)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), updateWithin)
		defer cancel()
		b, err := a.carriedBuild(h.Facts.Arch)
		var res remenv.SetupResult
		if err == nil {
			b.Under = under
			res, err = link.Install(ctx, h.Name, h.Target, b, from, progress)
		}
		var hello remenv.Hello
		if err == nil {
			var api remenv.API
			if api, err = link.Connect(h.Name, h.Target, b.Revision, h.Device); err == nil {
				hello, err = api.Hello(ctx)
				_ = api.Close()
			}
		}
		if err == nil && other && hello.SHA256 != b.SHA256 {
			err = fmt.Errorf("bento's server on %s still runs the build it ran: its setup neither handed over nor ended it", h.Name)
		}
		a.post(func() {
			at := a.now()
			if !chore {
				l.Doing, l.Chore = "", remenv.Chore{}
			}
			defer func() {
				for kind, took := range run.Took() {
					a.usual().Add(string(id), usualUpdate(kind), took, a.now())
				}
			}()
			if err != nil {
				ctx := analytics.WithActor(context.Background(), actor)
				again := errors.Is(err, remenv.ErrUpdateRefusedStarting)
				var streaming *remenv.RefusedStreaming
				if errors.As(err, &streaming) {
					run.Streaming, run.StreamingOthers = a.State.RemEnvTermTitles(id, streaming.Terms)
					if !chore {
						run.Waiting(err, at)
						w := a.waitRemEnvUpdate(id, &run, noticeID, streaming, ended, at)
						if at.Before(w.until) {
							a.showRemEnvWait(id, w, at)
							return
						}
						a.endRemEnvWait(id, w, run.WaitedOut(at), err)
						return
					}
				}
				if w := a.remEnvWaiting(id); w != nil {
					delete(a.remEnvsState().updateWaits, id)
				}
				step := ""
				if cur, ok := run.Running().Progress.Current(); ok {
					step = cur.Kind
				}
				l.UpdateNot = core.PageWords(run.FailedWhy(step, err, again))
				l.UpdateSaid = run.UnsentSaid(step, err)
				if again {
					l.UpdateAgain = at.Add(time.Minute)
					a.Analytics.Error(ctx, analytics.WrapFailure(err, func(u *reportpb.Usage) { u.RemoteEnvironments.ServerUpdated.RefusedAgentStarting++ }))
				} else {
					a.Analytics.Error(ctx, analytics.WrapFailure(err, func(u *reportpb.Usage) { u.RemoteEnvironments.ServerUpdated.Failed++ }))
				}
				shown(run.Failed(err, again, at))
				if n, ok := a.notice(noticeID); ok && n.Hidden {
					a.apply(at, core.SetNoticeHidden{ID: noticeID, Hidden: false})
				}
				ended(err)
				return
			}
			if w := a.remEnvWaiting(id); w != nil {
				delete(a.remEnvsState().updateWaits, id)
			}
			a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.RemoteEnvironments.ServerUpdated.Ok++ })
			l.Problem, l.UpdateNot = "", ""
			done := run.Done(res.Ended == "", at)
			done.Until = at.Add(DoneNoticeFor)
			shown(done)
			_ = a.Dispatch(at, core.SetRemEnvSetup{ID: id, Setup: h.Setup, Revision: hello.Revision, Version: hello.VersionOf(), InstallID: hello.InstallID, AgentsKept: res.Ended == "",
				Sent: remenv.SentServer{Revision: b.Revision, SHA256: b.SHA256, Signed: b.Signed}})
			a.refreshRemEnvAsked(id)
			ended(nil)
		})
	})
}

const readEvery = 30 * time.Second

const spaceEvery = 10 * time.Minute

const lightEvery = 5 * time.Second

func remEnvIsRead(h core.RemEnv) bool {
	return h.Revision != 0 && h.Setup.State == core.SetupDone
}

func (a *App) tickRemEnvReads(now time.Time) {
	if a.RemEnvs.Link == nil {
		return
	}
	hr := a.remEnvsState()
	for _, h := range a.State.Settings.RemEnvs {
		if !remEnvIsRead(h) || a.reachKnownDown(h.ID) {
			continue
		}
		l := a.remEnvLive(h.ID)
		if l.Reading || hr.lightReading[h.ID] {
			continue
		}
		switch {
		case now.Sub(hr.fullAt[h.ID]) >= readEvery:
			a.readRemEnvFull(h.ID, a.remEnvAPI)
		case a.readsLightly(h.ID) && now.Sub(hr.triedAt[h.ID]) >= lightEvery:
			a.lightReadRemEnv(h.ID)
		}
	}
}

func (a *App) readsLightly(id core.ID) bool {
	for i := range a.State.Agents {
		if h, _, ok := a.State.AgentRemEnvOf(&a.State.Agents[i]); ok && h.ID == id {
			return true
		}
	}
	return false
}

func (a *App) remEnvReadsWake() (time.Time, bool) {
	if a.RemEnvs.Link == nil || a.RemEnvs.run == nil {
		return time.Time{}, false
	}
	hr := a.remEnvsState()
	var next time.Time
	for _, h := range a.State.Settings.RemEnvs {
		if !remEnvIsRead(h) || !a.readsLightly(h.ID) || a.reachKnownDown(h.ID) {
			continue
		}
		l := hr.live[h.ID]
		if l == nil || l.Reading || hr.lightReading[h.ID] {
			continue
		}
		if at := hr.triedAt[h.ID].Add(lightEvery); next.IsZero() || at.Before(next) {
			next = at
		}
	}
	return next, !next.IsZero()
}

func (a *App) FreeUpRemEnvSpace(id core.ID) {
	h, ok := a.State.RemEnv(id)
	if !ok || a.RemEnvs.Link == nil || h.Revision == 0 {
		return
	}
	l := a.remEnvLive(id)
	if l.Doing != "" {
		return
	}
	ctx, cancel := a.beginRemEnvChore(h, "free-space", "Freeing up space…", "Freeing up space on "+h.Name, true, []core.RemEnvChoreStep{
		{Kind: "free", Doing: "Freeing up space on " + h.Name, Done: "Freed up space on " + h.Name, Who: "Docker on " + h.Name + " is removing unused images and its build cache"},
	}, 10*time.Minute)
	a.choreAgain(id, func() { a.FreeUpRemEnvSpace(id) })
	which := h.Docker
	if which == "" {
		which = remenv.AnswerAccount
	}
	a.background(func() {
		defer cancel()
		var d remenv.DiskUse
		done := "Space on " + h.Name + " is freed up"
		api, release, err := a.remEnvAPIAsked(h)
		if err == nil {
			var fresh remenv.API
			var freshDone func()
			fresh, freshDone, err = a.remEnvServerFirst(ctx, h, api, serverFirstSay{before: "before Free Up Space", under: true,
				updating: func(uint64, string) {
					a.choreFirst(id, "Updating bento's server on "+h.Name+" first…", core.RemEnvChoreStep{Kind: "server-first",
						Doing: "Updating bento's server on " + h.Name + " first", Done: "bento's server on " + h.Name + " came first",
						Who: "This Mac is updating bento's server on " + h.Name + " first"})
				},
				notUpdated: func(string) {}})
			a.post(func() {
				if r := a.remEnvsState().chores[id]; r != nil && l.Doing != "" {
					l.Doing = "Freeing up space…"
				}
			})
			a.choreStep(id, "free")
			if err == nil {
				if hello, herr := fresh.Hello(ctx); herr == nil && hello.Revision != 0 && hello.Revision < remenvapi.FreeUpSaysSince {
					done = "Asked Docker on " + h.Name + " to free up space; bento's server there is too old to say whether it did."
				}
				d, err = fresh.FreeUpSpace(ctx, which)
				freshDone()
			}
			release()
		}
		a.post(func() {
			a.endRemEnvChore(id, err, done, "", "Space on "+h.Name+" wasn't freed up")
			if err != nil {
				l.Said = remenv.After("Space on "+h.Name+" wasn't freed up", err)
				if older := a.serverOlder(id); older != "" {
					if !strings.ContainsAny(l.Said[len(l.Said)-1:], ".?!") {
						l.Said += "."
					}
					l.Said += " " + older
				}
				return
			}
			l.Disk, l.DiskAt = d, a.now()
		})
	})
}

func (a *App) TakeBackRemEnvSignInOf(id core.ID, device string) {
	h, ok := a.State.RemEnv(id)
	if !ok || a.RemEnvs.Link == nil || h.Revision == 0 || device == "" || device == h.Device {
		return
	}
	l := a.remEnvLive(id)
	if l.Doing != "" {
		return
	}
	ctx, cancel := a.beginRemEnvChore(h, "take-back-of", "Taking back its keys…", "Removing a Mac from "+h.Name, false, []core.RemEnvChoreStep{
		{Kind: "take-back", Doing: "Removing a Mac from " + h.Name, Done: "Removed a Mac from " + h.Name, Who: "bento's server on " + h.Name + " is removing that Mac's keys and ChatGPT sign-ins"},
	}, time.Minute)
	a.choreAgain(id, func() { a.TakeBackRemEnvSignInOf(id, device) })
	a.background(func() {
		defer cancel()
		api, release, err := a.remEnvAPIAsked(h)
		notEnded := 0
		if err == nil {
			if notEnded, err = api.TakeBack(ctx, device); errors.Is(err, remenv.ErrNoTakeBack) {
				err = remEnvNeedsNewer("Removing a Mac", h.Name)
			}
			release()
		}
		a.post(func() {
			a.endRemEnvChore(id, err, "The Mac is removed from "+h.Name, "", "The Mac wasn't removed from "+h.Name)
			if err != nil {
				l.Said = remenv.After("It wasn't removed", err)
				return
			}
			if notEnded > 0 {
				l.Said = "It was removed, but OpenAI didn't say it ended its ChatGPT sign-in for " + h.Name + ": sign that session out at chatgpt.com › Settings › Security."
			}
			a.refreshRemEnvAsked(id)
		})
	})
}

func (a *App) LetRemEnvMacBack(id core.ID, device string) {
	h, ok := a.State.RemEnv(id)
	if !ok || a.RemEnvs.Link == nil || h.Revision == 0 || device == "" || device == h.Device {
		return
	}
	l := a.remEnvLive(id)
	if l.Doing != "" {
		return
	}
	ctx, cancel := a.beginRemEnvChore(h, "let-back", "Letting it back…", "Allowing a Mac on "+h.Name+" again", false, []core.RemEnvChoreStep{
		{Kind: "let-back", Doing: "Allowing a Mac on " + h.Name + " again", Done: "Allowed a Mac on " + h.Name + " again", Who: "bento's server on " + h.Name + " is letting that Mac back"},
	}, time.Minute)
	a.choreAgain(id, func() { a.LetRemEnvMacBack(id, device) })
	a.background(func() {
		defer cancel()
		api, release, err := a.remEnvAPIAsked(h)
		if err == nil {
			err = api.LetBack(ctx, device)
			release()
		}
		a.post(func() {
			a.endRemEnvChore(id, err, "The Mac is allowed on "+h.Name+" again", "", "The Mac wasn't allowed on "+h.Name+" again")
			if err != nil {
				l.Said = remenv.After("It wasn't let back", err)
				return
			}
			a.refreshRemEnvAsked(id)
		})
	})
}

func usualUpdate(kind string) string { return "update:" + kind }

const choreLook = "look"

func lookAgain(name string) core.RemEnvChoreStep {
	return core.RemEnvChoreStep{Kind: choreLook, Doing: "Looking at " + name + " again", Done: "Looked at " + name + " again", Who: "ssh is looking at " + name + " again"}
}
