package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/semver"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

const RemEnvTermPrefix = "hostterm:"

func RemEnvTermID(id core.ID) core.ID { return core.RemEnvTermID(id) }

func (a *App) RemEnvTerminal(paneID core.ID) agents.Terminal {
	if !strings.HasPrefix(string(paneID), RemEnvTermPrefix) {
		return nil
	}
	id := core.ID(strings.TrimPrefix(string(paneID), RemEnvTermPrefix))
	if s, ok := a.remEnvsState().terms[id]; ok {
		return s
	}
	if s := a.startRemEnvTerminal(id); s != nil {
		return s
	}
	return nil
}

func (a *App) startRemEnvTerminal(id core.ID) *term.Session {
	h, ok := a.State.RemEnv(id)
	if !ok || a.RemEnvs.Link == nil {
		return nil
	}
	if a.serverKeepsTerminals(h) && a.NewEmulator != nil {
		s := a.startServerTerminal(h)
		if s != nil {
			a.watchRemEnvBlock(id, s)
		}
		return s
	}
	if a.StartTerminal == nil {
		return nil
	}
	prog, args, err := a.RemEnvs.Link.Terminal(h.Target)
	if err != nil {
		return nil
	}
	s, err := a.StartTerminal(term.Options{Command: prog, Args: args, Dir: a.homeDir(), Cols: 100, Rows: 12, Env: a.Files.Environ(), OnOutput: a.OnOutput})
	if err != nil {
		return nil
	}
	a.remEnvsState().terms[id] = s
	a.watchRemEnvBlock(id, s)
	return s
}

func (a *App) serverKeepsTerminals(h core.RemEnv) bool {
	if h.Revision == 0 {
		return false
	}
	caps, ok := a.remEnvsState().caps[h.ID]
	return ok && slices.Contains(caps, remenvv1.Terminals_Create_FullMethodName) && slices.Contains(caps, remenvapi.StreamTerminals)
}

func remEnvCapsNow(ctx context.Context, known []string, api remenv.API) ([]string, error) {
	if len(known) > 0 {
		return known, nil
	}
	hello, err := api.Hello(ctx)
	if err != nil {
		return nil, err
	}
	return hello.Capabilities, nil
}

func (a *App) noteCaps(id core.ID, caps []string) {
	st := a.remEnvsState()
	if old, ok := st.caps[id]; !ok || !slices.Equal(old, caps) {
		a.watchWakes.wake(id)
	}
	st.caps[id] = caps
}

func (a *App) startServerTerminal(h core.RemEnv) *term.Session {
	ht := a.remEnvsState()
	s := a.serverTerminal("", h, remenv.TermSpec{}, termGrid{cols: 100, rows: 12}, func(id string) {
		ht.mu.Lock()
		ht.remote[h.ID] = id
		ht.mu.Unlock()
		a.keepRemEnvBlockTerm(h.ID, id)
	}, func(keys []byte, delivered bool) { a.remEnvBlockKeys(h.ID, keys, delivered) })
	if s != nil {
		ht.terms[h.ID] = s
	}
	return s
}

func (a *App) serverTerminal(pane core.ID, h core.RemEnv, spec remenv.TermSpec, g termGrid, kept func(id string), sent func(keys []byte, delivered bool)) *term.Session {
	road := a.remEnvTermRoad(pane, h, g, nil, nil)
	road.sent = sent
	return a.keptTerminal(road, g.cols, g.rows, func(ctx context.Context, api remenv.API, _ io.Writer, cols, rows int) (string, error) {
		spec.Cols, spec.Rows = cols, rows
		return api.CreateTerminal(ctx, spec)
	}, kept, nil)
}

func (a *App) serverTerminalWith(pane core.ID, h core.RemEnv, g termGrid, create func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error), kept func(id string), link linkSaid) *term.Session {
	return a.serverTerminalWaiting(pane, h, g, create, kept, link, nil, nil)
}

func (a *App) serverTerminalWaiting(pane core.ID, h core.RemEnv, g termGrid, create func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error), kept func(id string), link linkSaid, waitFresh func(ctx context.Context) (remenv.API, func(), error), ended func(id string, err error)) *term.Session {
	return a.serverTerminalStopping(pane, h, g, create, kept, link, waitFresh, ended, nil)
}

type remEnvStops struct {
	unreached func(gone <-chan struct{}, err error)
	neverRan  func(gone <-chan struct{}, code int, screen string)
}

func (a *App) serverTerminalStopping(pane core.ID, h core.RemEnv, g termGrid, create func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error), kept func(id string), link linkSaid, waitFresh func(ctx context.Context) (remenv.API, func(), error), ended func(id string, err error), stops *remEnvStops) *term.Session {
	road := a.remEnvTermRoad(pane, h, g, waitFresh, stops)
	if ended != nil {
		made := create
		create = func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error) {
			id, err := made(ctx, api, screen, cols, rows)
			ended(id, err)
			return id, err
		}
	}
	return a.keptTerminal(countedRoad(road, ended), g.cols, g.rows, create, kept, link)
}

func (a *App) remEnvTermRoad(pane core.ID, h core.RemEnv, g termGrid, waitFresh func(ctx context.Context) (remenv.API, func(), error), stops *remEnvStops) termRoad {
	hl, name, target, rev := a.RemEnvs.Link, h.Name, h.Target, h.Revision
	ht := a.remEnvsState()
	var attached atomic.Pointer[string]
	road := termRoad{
		pane: pane,
		password: func() (bool, bool) {
			id := attached.Load()
			if id == nil {
				return false, false
			}
			return ht.passwordOf(*id)
		},
		unreachable: func(gone <-chan struct{}, err error) string {
			if stops != nil {
				stops.unreached(gone, err)
				return ""
			}
			return remEnvNotReached(name, err)
		},
		notStarted: func(err error) string { return remEnvNotStarted(name, err) },
		fresh: func(ctx context.Context) (remenv.API, func(), error) {
			api, _, release, err := a.remEnvAPIFresh(ctx, h)
			return api, release, err
		},
		known: func() (remenv.API, func(), error) { return a.remEnvAPI(h) },
		attach: func(ctx context.Context, id string, from *uint64) (remenv.TermStream, error) {
			attached.Store(&id)
			if fa, ok := hl.(remenv.FromAttacher); ok {
				return fa.AttachTerminalFrom(ctx, name, target, rev, id, from, func(f remenv.Front) { a.setFront(ht, id, f) })
			}
			if fa, ok := hl.(remenv.FrontAttacher); ok {
				return fa.AttachTerminalFront(ctx, name, target, rev, id, func(f remenv.Front) { a.setFront(ht, id, f) })
			}
			return hl.AttachTerminal(ctx, name, target, rev, id)
		},
		counted: func(id string, n int64) { ht.counted(h.ID, id, n) },
		said: func(id, event string, err error, tries int) {
			a.logLink(name, id, event, err, tries)
		},
		keys:      func(id, event string, waited time.Duration) { a.logKeys(name, id, event, waited) },
		waitFresh: waitFresh,
		waitSize:  g.wait,
		watch:     func(drop func()) func() { return a.watchLink(h, drop) },
	}
	if pane != "" && waitFresh == nil {
		road.reach = func(ctx context.Context, err error) (func(), error) { return a.reachWait(ctx, h, pane, err) }
		road.knownDown = func() bool { return a.reachTold(h.ID) }
	}
	if stops != nil {
		road.neverRan = stops.neverRan
	}
	road.agent = a.agentPane(pane)
	return road
}

func remEnvNotReached(remEnv string, err error) string {
	return remEnvUnreachedFailed(remEnv, "", err).Error()
}

func remEnvNotStarted(remEnv string, err error) string {
	var cs *cancelledStart
	if errors.As(err, &cs) {
		return cs.Sentence()
	}
	var stopped stoppedOnStep
	if errors.As(err, &stopped) {
		return ""
	}
	var ts remEnvToolsStop
	if errors.As(err, &ts) {
		return ts.sentence
	}
	var failed *remenv.Failed
	if errors.As(err, &failed) {
		return failed.Error()
	}
	return remenv.After("bento's server on "+remEnv+" didn't start it", err)
}

type termRoad struct {
	unreachable func(gone <-chan struct{}, err error) string
	notStarted  func(err error) string
	fresh       func(ctx context.Context) (remenv.API, func(), error)
	known       func() (remenv.API, func(), error)
	attach      func(ctx context.Context, id string, from *uint64) (remenv.TermStream, error)
	counted     func(id string, n int64)
	foreground  func() (pgrp, program int, ok bool)
	password    func() (on, known bool)
	preload     []byte
	waitFresh   func(ctx context.Context) (remenv.API, func(), error)
	reach       func(ctx context.Context, err error) (front func(), werr error)
	knownDown   func() bool
	waitSize    bool
	placeholder *term.Screen
	agent       bool
	from        *uint64
	fromTerm    string
	pane        core.ID
	neverRan    func(gone <-chan struct{}, code int, screen string)
	watch       func(drop func()) (forget func())
	said        func(id, event string, err error, tries int)
	keys        func(id, event string, waited time.Duration)
	sent        func(keys []byte, delivered bool)
}

const keptSizeWait = 250 * time.Millisecond

func (a *App) keptTerminal(road termRoad, cols, rows int, create func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error), kept func(id string), link linkSaid) *term.Session {
	s, err := a.keptTerminalOr(road, cols, rows, create, kept, link)
	if err != nil {
		a.lookDidntStart(road.pane, err)
	}
	return s
}

var errNoScreen = errors.New("this bento has no terminal screen to show it on")

func (a *App) keptTerminalOr(road termRoad, cols, rows int, create func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error), kept func(id string), link linkSaid) (*term.Session, error) {
	if a.NewEmulator == nil {
		return nil, errNoScreen
	}
	emu, err := a.NewEmulator(cols, rows)
	if err != nil {
		return nil, err
	}
	a.resumeKept(&road)
	if link == nil {
		link = func(bool, bool, time.Time) {}
	}
	var mu sync.Mutex
	var stream remenv.TermStream
	size := [2]int{cols, rows}
	paneSized := false
	sized := make(chan struct{})
	var self atomic.Pointer[term.Session]
	var sizedOnce sync.Once
	setStream := func(st remenv.TermStream) {
		mu.Lock()
		stream = st
		mu.Unlock()
	}
	made := make(chan *term.Session, 1)
	said := func() {
		self := <-made
		made <- self
		if self != nil {
			a.saidByBento.Store(self, true)
		}
	}
	prog := func(tty term.TTY) error {
		var closing <-chan struct{}
		if c, ok := tty.(term.Closing); ok {
			closing = c.Closing()
		}
		ctx := whileTabOpen(context.Background(), closing)
		gone := make(chan struct{})
		var over sync.Once
		finished := make(chan struct{})
		exitedNow := func() bool {
			select {
			case <-finished:
				return true
			default:
				return false
			}
		}
		defer over.Do(func() { close(finished) })
		var lost atomic.Bool
		var termID atomic.Pointer[string]
		crash.Go("hostterm", func() {
			buf := make([]byte, 4096)
			for {
				n, err := tty.Read(buf)
				if n > 0 {
					keys := append([]byte(nil), buf[:n]...)
					w := watchKeys(road.keys, &termID)
					delivered := false
					for !lost.Load() {
						mu.Lock()
						st := stream
						mu.Unlock()
						if st != nil {
							if st.Input(keys) == nil {
								delivered = true
								break
							}
						}
						if exitedNow() || lost.Load() {
							break
						}
						time.Sleep(50 * time.Millisecond)
					}
					w.done(delivered)
					if road.sent != nil {
						road.sent(keys, delivered)
					}
				}
				if err != nil {
					close(gone)
					mu.Lock()
					if stream != nil {
						_ = stream.Close()
					}
					mu.Unlock()
					return
				}
			}
		})
		if road.waitSize {
			select {
			case <-sized:
			case <-time.After(keptSizeWait):
				if grid, ok := a.tabGrid(); ok {
					if s := self.Load(); s != nil {
						_ = s.Resize(grid[0], grid[1])
					} else {
						mu.Lock()
						if !paneSized {
							size = grid
						}
						mu.Unlock()
					}
				}
			}
		}
		var api remenv.API
		release := func() {}
		var err error
		if road.reach != nil && road.knownDown() {
			err = errReachKnownDown
		} else {
			api, release, err = road.fresh(ctx)
		}
		if err != nil && road.waitFresh != nil {
			api, release, err = road.waitFresh(ctx)
		}
		waited := false
		var front func()
		defer func() {
			if front != nil {
				front()
			}
		}()
		for err != nil && road.reach != nil {
			waited = true
			lost.Store(true)
			link(true, false, a.now().Add(reachFirstWait))
			if err == errReachKnownDown {
				err = nil
			}
			var werr error
			if front, werr = road.reach(ctx, err); werr != nil {
				return nil
			}
			ctx = context.WithValue(ctx, reachWaitedKey{}, true)
			api, release, err = road.fresh(ctx)
		}
		if err != nil {
			said()
			if say := road.unreachable(closing, err); say != "" {
				fmt.Fprintf(tty, "%s\r\n", say)
			}
			return term.NotRun{Err: err}
		}
		mu.Lock()
		cols, rows := size[0], size[1]
		mu.Unlock()
		id, err := create(ctx, api, tty, cols, rows)
		release()
		if err != nil && waited && errors.Is(err, errGoneThere) {
			link(false, true, time.Time{})
			return errGoneThere
		}
		if err != nil {
			said()
			if say := road.notStarted(err); say != "" {
				fmt.Fprintf(tty, "%s\r\n", say)
			}
			return term.NotRun{Err: err}
		}
		termID.Store(&id)
		kept(id)
		lost.Store(false)
		down, again, wait := waited, false, time.Second
		var at uint64
		counted := road.from != nil && road.fromTerm == id
		if counted {
			at = *road.from
		}
		counter, _ := tty.(term.Counter)
		tries, lastWhy := 0, ""
		note := func(event string, err error) {
			if road.said == nil {
				return
			}
			why := ""
			if err != nil {
				why = err.Error()
			}
			if event != "back" && event != "dropped" && why == lastWhy {
				return
			}
			lastWhy = why
			if event == "dropped" {
				lastWhy = ""
			}
			road.said(id, event, err, tries)
		}
		for {
			var from *uint64
			if counted && counter != nil {
				from = &at
			}
			st, err := road.attach(ctx, id, from)
			if err != nil && down {
				tries++
				note("try failed", err)
			}
			if err == nil {
				start, counting := uint64(0), false
				if c, ok := st.(remenv.Counted); ok {
					start, counting = c.Start()
				}
				resumed := counting && from != nil && start == *from
				if resumed && !counter.Adopt(start) && !again {
					_ = st.Close()
					counted = false
					continue
				}
				if again && !resumed {
					_, _ = tty.Write([]byte("\x1b[H\x1b[2J\x1b[3J"))
				}
				at, counted = start, counting && counter != nil
				if !counted && counter != nil {
					counter.Uncounted()
				}
				mu.Lock()
				select {
				case <-gone:
					mu.Unlock()
					_ = st.Close()
					return nil
				default:
				}
				stream = st
				mu.Unlock()
				lost.Store(false)
				mu.Lock()
				c, r := size[0], size[1]
				mu.Unlock()
				_ = st.Resize(c, r)
				if down {
					tries++
					note("back", nil)
					tries, lastWhy = 0, ""
					link(false, false, time.Time{})
					down, wait = false, time.Second
				}
				if front != nil {
					front()
					front = nil
				}
				forget := func() {}
				var cut atomic.Bool
				if road.watch != nil {
					forget = road.watch(func() {
						cut.Store(true)
						_ = st.Close()
					})
				}
				exited, code := false, 0
				var ended error
				old := false
				replayer, hasReplayer := tty.(term.Replayer)
				for {
					out, ex, c, err := st.Recv()
					if errors.Is(err, remenv.ErrTermReplay) {
						old = true
						continue
					}
					var rs remenv.ErrTermReplaySize
					if errors.As(err, &rs) {
						if hasReplayer && old {
							replayer.ReplaySize(rs.Cols, rs.Rows)
						}
						continue
					}
					if errors.Is(err, remenv.ErrTermLive) {
						old = false
						if hasReplayer {
							replayer.ReplayDone()
						}
						continue
					}
					var modes remenv.ErrTermModes
					if errors.As(err, &modes) {
						_, _ = tty.Write(modes.VT)
						continue
					}
					if errors.Is(err, remenv.ErrTermMovedOn) {
						var by remenv.ErrTermMovedOnBy
						if counted && errors.As(err, &by) {
							at += by.Skipped
						} else if counted {
							counted = false
							counter.Uncounted()
						}
						_, _ = tty.Write([]byte("\x1b[H\x1b[2J"))
						continue
					}
					if err != nil {
						ended = err
						break
					}
					if ex {
						exited, code = true, c
						break
					}
					if road.counted != nil {
						road.counted(id, int64(len(out)))
					}
					show := tty.Write
					if hasReplayer && old {
						show = replayer.Replay
					}
					if counted {
						at += uint64(len(out))
						end := at
						show = func(b []byte) (int, error) { return counter.WriteAt(b, end) }
						if hasReplayer && old {
							show = func(b []byte) (int, error) { return counter.ReplayAt(b, end) }
						}
					}
					if _, err := show(out); err != nil {
						ended = err
						break
					}
				}
				if old && hasReplayer {
					replayer.ReplayDone()
				}
				forget()
				if cut.Load() {
					exited, ended = false, errNoAnswerAfterWake
				}
				_ = st.Close()
				setStream(nil)
				select {
				case <-gone:
				default:
					if !exited {
						note("dropped", ended)
					}
				}
				if exited {
					if road.neverRan != nil && dockerNeverRan(code) {
						screen := ""
						if s := self.Load(); s != nil {
							screen = s.Text(false)
						}
						if dockerSpoke(screen) {
							road.neverRan(closing, code, screen)
							return term.NotRun{Err: term.ExitCode(code)}
						}
					}
					if code != 0 {
						return term.ExitCode(code)
					}
					return nil
				}
			}
			select {
			case <-gone:
				return nil
			default:
			}
			lost.Store(true)
			again = true
			if road.reach != nil {
				if !down {
					down = true
					link(true, false, a.now().Add(reachFirstWait))
				}
				var api remenv.API
				release, kerr := func() {}, error(errReachKnownDown)
				if !road.knownDown() {
					api, release, kerr = road.known()
				}
				if kerr == nil {
					mu.Lock()
					cols, rows := size[0], size[1]
					mu.Unlock()
					var exited bool
					exited, kerr = api.ResizeTerminal(ctx, id, cols, rows)
					release()
					if errors.Is(kerr, remenv.ErrNoTerminal) || kerr == nil && exited {
						note("gone there", kerr)
						link(false, true, time.Time{})
						return errGoneThere
					}
				}
				if kerr == nil {
					select {
					case <-gone:
						return nil
					case <-time.After(wait):
					}
					wait = min(wait*2, 10*time.Second)
					continue
				}
				note("check failed", kerr)
				if front, err = road.reach(ctx, kerr); err != nil {
					return nil
				}
				continue
			}
			down = true
			link(true, false, a.now().Add(wait))
			select {
			case <-gone:
				return nil
			case <-time.After(wait):
			}
			wait = min(wait*2, 10*time.Second)
			api, release, err := road.known()
			if err == nil {
				mu.Lock()
				cols, rows := size[0], size[1]
				mu.Unlock()
				var exited bool
				exited, err = api.ResizeTerminal(ctx, id, cols, rows)
				release()
				if errors.Is(err, remenv.ErrNoTerminal) || err == nil && exited {
					note("gone there", err)
					link(false, true, time.Time{})
					return errGoneThere
				}
			}
			if err != nil {
				note("check failed", err)
			}
		}
	}
	s, err := term.StartPipe(emu, term.Options{Cols: cols, Rows: rows, OnOutput: a.OnOutput, Foreground: road.foreground, PasswordPrompt: road.password, Preload: road.preload, Placeholder: road.placeholder, Agent: road.agent, Resized: func(c, r int) {
		mu.Lock()
		size, paneSized = [2]int{c, r}, true
		st := stream
		mu.Unlock()
		sizedOnce.Do(func() { close(sized) })
		if st != nil {
			_ = st.Resize(c, r)
		}
	}}, prog)
	made <- s
	if err != nil {
		return nil, err
	}
	self.Store(s)
	return s, nil
}

func dockerNeverRan(code int) bool { return code == 125 || code == 126 || code == 127 }

func dockerSpoke(screen string) bool {
	for line := range strings.Lines(screen) {
		if strings.HasPrefix(strings.TrimSpace(line), "docker: ") {
			return true
		}
	}
	return false
}

func (a *App) remEnvShellHeld(paneID core.ID, wt core.Worktree) bool {
	sp, _, ok := a.worktreeOf(wt.ID)
	if !ok || a.fileGate(a.now(), paneID, sp) {
		return false
	}
	st := a.remEnvsState()
	if st.shellStopped == nil {
		st.shellStopped = map[core.ID]bool{}
	}
	st.shellStopped[paneID] = true
	if _, _, p, ok := a.State.Pane(paneID); ok && p.RemEnvTerm != "" {
		a.apply(a.now(), core.SetPaneRemEnvTerm{PaneID: paneID})
	}
	return true
}

func (a *App) startRemEnvShell(paneID core.ID, wt core.Worktree, p core.Pane) *term.Session {
	h, ok := a.State.RemEnv(wt.RemEnv)
	if !ok || a.RemEnvs.Link == nil {
		return nil
	}
	_, remote, ok := remenv.SplitRemEnvPath(wt.Path)
	if !ok {
		return nil
	}
	had := p.RemEnvTerm
	dir := remEnvShellDir(p.Cwd, remote)
	if p.InSandbox && had == "" && a.remEnvShellHeld(paneID, wt) {
		return nil
	}
	if p.InSandbox {
		return a.startRemEnvContainerShell(paneID, h, wt, p, remote, dir)
	}
	return a.serverTerminalWith(paneID, h, a.paneGrid(paneID, had != ""), func(ctx context.Context, api remenv.API, _ io.Writer, cols, rows int) (string, error) {
		if had != "" {
			if runs, err := a.keptRuns(ctx, api, h, paneID, had, cols, rows); err != nil {
				return "", err
			} else if runs {
				return had, nil
			}
		}
		id, err := api.CreateTerminal(ctx, remenv.TermSpec{Dir: dir, Cols: cols, Rows: rows, ShellIntegration: !a.State.Settings.ShellIntegrationOff})
		if err == nil {
			a.noteStartedUnder(paneID, semver.Version{})
		}
		return id, err
	}, a.keepRemEnvPaneTerm(paneID, h), a.remEnvPaneLink(paneID))
}

func remEnvShellDir(cwd, worktree string) string {
	if _, remote, ok := remenv.SplitRemEnvPath(cwd); ok {
		cwd = remote
	}
	if d := insideRemEnvWorktree(cwd, worktree); d != "" {
		return d
	}
	return worktree
}

func (a *App) keepRemEnvPaneTerm(paneID core.ID, h core.RemEnv) func(id string) {
	return a.keepRemEnvPaneTermOf(paneID, h, false)
}

func (a *App) keepRemEnvPaneTermOf(paneID core.ID, h core.RemEnv, joined bool) func(id string) {
	remEnv := h.ID
	return func(id string) {
		a.post(func() {
			a.remEnvsState().paneTerms[paneID] = remEnvPaneTerm{remEnv: remEnv, term: id, joined: joined}
			if _, ok := a.State.RemEnv(remEnv); !ok {
				a.closeRemEnvPaneTermOn(h, paneID)
				return
			}
			if a.broughtBackAfterStop(paneID, id) {
				if st := a.stoppedForMove[paneID]; st.owner.late != nil {
					select {
					case <-st.owner.lateWanted:
						select {
						case st.owner.late <- id:
							delete(a.remEnvsState().paneTerms, paneID)
							return
						default:
						}
					default:
					}
				}
				a.closeRemEnvPaneTermOn(h, paneID)
				return
			}
			if _, _, p, ok := a.State.Pane(paneID); ok && p.RemEnvTerm != id {
				a.apply(a.now(), core.SetPaneRemEnvTerm{PaneID: paneID, Term: id})
			}
		})
	}
}

func (a *App) broughtBackAfterStop(paneID core.ID, id string) bool {
	_, _, p, ok := a.State.Pane(paneID)
	if !ok || p.MoveStop == nil && (p.ContinueNext == nil || !p.ContinueNext.Ended) {
		return false
	}
	st := a.stoppedForMove[paneID]
	return st != nil && st.owner.remTerm != id
}

type linkSaid func(down, gone bool, next time.Time)

func (a *App) remEnvPaneLink(paneID core.ID) linkSaid {
	return func(down, gone bool, next time.Time) {
		a.post(func() {
			_, wt, p, ok := a.State.Pane(paneID)
			if !ok || p.RemEnvLinkDown == down && !gone && p.RemEnvLinkNextTry.Equal(next) {
				return
			}
			since := p.RemEnvLinkSince
			if !p.RemEnvLinkDown {
				since = a.now()
			}
			a.apply(a.now(), core.SetPaneRemEnvLink{PaneID: paneID, Down: down, Gone: gone, Since: since, NextTry: next})
			if p.RemEnvLinkDown == down && !gone {
				return
			}
			if gone && p.Kind == core.PaneAgent {
				a.remEnvAgentsEnded(wt.RemEnv)
			}
			if !down && !gone {
				if ag := a.State.AgentPtr(paneID); ag != nil {
					a.deliverOutbox(a.now(), ag.ID)
				}
			}
		})
	}
}

func (a *App) remEnvAgentsEnded(remEnv core.ID) {
	h, ok := a.State.RemEnv(remEnv)
	if !ok {
		return
	}
	var panes []core.ID
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.RemEnv != remEnv {
				continue
			}
			for _, tab := range wt.Tabs {
				for _, p := range tab.Panes {
					if p.Kind == core.PaneAgent && p.RemEnvEnded {
						panes = append(panes, p.ID)
					}
				}
			}
		}
	}
	if len(panes) == 0 {
		return
	}
	kind := "remote-environment-ended:" + string(remEnv)
	for _, n := range a.State.Notices {
		if n.Kind == kind {
			a.apply(a.now(), core.DismissNotice{ID: n.ID})
		}
	}
	title := "An agent on " + h.Name + " ended"
	if len(panes) > 1 {
		title = fmt.Sprintf("%d agents on %s ended", len(panes), h.Name)
	}
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{Kind: kind, Title: title,
		Body:    h.Name + " or bento's server restarted, stopping its agents.",
		Actions: []core.NoticeAction{{Label: "Resume", Cmd: core.RestartAgents{PaneIDs: panes}}}}})
}

func (a *App) closeRemEnvPaneTerm(paneID core.ID) (ended func()) {
	a.DropRemEnvCopy(paneID)
	pt, ok := a.remEnvsState().paneTerms[paneID]
	if !ok {
		return func() {}
	}
	if h, ok := a.State.RemEnv(pt.remEnv); ok {
		return a.closeRemEnvPaneTermOn(h, paneID)
	}
	return func() {}
}

func (a *App) closeRemEnvPaneTermOn(h core.RemEnv, paneID core.ID) (ended func()) {
	a.endForwards(paneID)
	a.stopRemEnvTools(paneID)
	pt := a.remEnvsState().paneTerms[paneID]
	delete(a.remEnvsState().paneTerms, paneID)
	link := a.RemEnvs.Link
	if link == nil || pt.term == "" || pt.joined {
		return func() {}
	}
	_, kept := a.State.RemEnv(h.ID)
	if kept && a.reachTold(h.ID) {
		a.reachCloseLater(h, pt.term)
		return func() {}
	}
	return a.backgroundDone(func() {
		api, release, err := a.remEnvAPI(h)
		if err != nil {
			if kept {
				a.reachCloseLater(h, pt.term)
			}
			return
		}
		defer release()
		_ = api.CloseTerminal(context.Background(), pt.term)
	})
}

type remEnvFront struct {
	argv                    []string
	pid                     int
	password, passwordKnown bool
	cwd                     string
}

func (a *App) setFront(h *remEnvsRun, id string, f remenv.Front) {
	h.setFront(id, f)
	if remEnv, ended := h.blocks.front(id, len(f.Argv) > 0 && f.PID > 0); ended {
		a.remEnvBlockEnded(remEnv)
	}
}

func (h *remEnvsRun) setFront(id string, f remenv.Front) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.fronts == nil {
		h.fronts = map[string]remEnvFront{}
	}
	if len(f.Argv) == 0 || f.PID <= 0 {
		f.Argv, f.PID = nil, 0
	}
	if f.Argv == nil && f.Cwd == "" && !f.PasswordKnown {
		delete(h.fronts, id)
		return
	}
	h.fronts[id] = remEnvFront{argv: f.Argv, pid: f.PID, cwd: f.Cwd, password: f.Password, passwordKnown: f.PasswordKnown}
}

func (h *remEnvsRun) frontOf(id string) ([]string, int, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	f, ok := h.fronts[id]
	return f.argv, f.pid, ok && f.argv != nil
}

func (h *remEnvsRun) passwordOf(id string) (on, known bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	f := h.fronts[id]
	return f.password, f.passwordKnown
}

func (h *remEnvsRun) cwdOf(id string) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	f, ok := h.fronts[id]
	return f.cwd, ok && f.cwd != ""
}

func (a *App) remEnvShellFront(paneID core.ID) func() ([]string, int, bool) {
	return func() ([]string, int, bool) {
		pt, ok := a.remEnvsState().paneTerms[paneID]
		if !ok {
			return nil, 0, false
		}
		return a.remEnvsState().frontOf(pt.term)
	}
}

func (a *App) remEnvShellCwd(paneID core.ID, remEnv core.ID, inSandbox bool) func() (string, bool) {
	if inSandbox {
		return nil
	}
	return func() (string, bool) {
		pt, ok := a.remEnvsState().paneTerms[paneID]
		if !ok {
			return "", false
		}
		cwd, ok := a.remEnvsState().cwdOf(pt.term)
		if !ok {
			return "", false
		}
		return remenv.RemEnvPath(string(remEnv), cwd), true
	}
}

func (h *remEnvsRun) counted(id core.ID, termID string, n int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.bytes[id] += n
	if h.termBytes == nil {
		h.termBytes = map[core.ID]map[string]int64{}
	}
	if h.termBytes[id] == nil {
		h.termBytes[id] = map[string]int64{}
	}
	h.termBytes[id][termID] += n
}

func (a *App) RemEnvTerminalsBytes(id core.ID) map[string]int64 {
	h := a.remEnvsState()
	h.mu.Lock()
	defer h.mu.Unlock()
	return maps.Clone(h.termBytes[id])
}

func (a *App) RemEnvTerminalBytes(id core.ID) int64 {
	h := a.remEnvsState()
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.bytes[id]
}

func (a *App) homeDir() string {
	home, _ := a.Files.UserHomeDir()
	return home
}

func (a *App) RunRemEnvLines(id core.ID, lines remenv.RootLines) {
	if lines.ForAdmin || len(lines.Lines) == 0 || a.remEnvBlockRunning(id) {
		return
	}
	t := a.remEnvsState().terms[id]
	if t != nil {
		if ended, _ := t.Exited(); ended {
			delete(a.remEnvsState().terms, id)
			t = nil
		}
	}
	if t == nil {
		t = a.startRemEnvTerminal(id)
	}
	if t == nil {
		return
	}
	a.beginRemEnvBlock(id, lines)
	_ = t.Write([]byte(lines.RunCommand()))
	if r := a.remEnvsState().setups[id]; r != nil {
		r.poke(wakeMsg{linesRun: true})
	}
}

func (a *App) stopRemEnvTerminal(remEnv core.RemEnv) {
	id := remEnv.ID
	h := a.remEnvsState()
	if s, ok := h.terms[id]; ok {
		delete(h.terms, id)
		s.Kill()
	}
	h.blocks.drop(id)
	h.mu.Lock()
	remote := h.remote[id]
	delete(h.remote, id)
	h.mu.Unlock()
	if remote != "" && remEnv.Revision != 0 && a.RemEnvs.Link != nil {
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if api, release, err := a.remEnvAPI(remEnv); err == nil {
				_ = api.CloseTerminal(ctx, remote)
				release()
			}
		})
	}
}

func (a *App) RemEnvTerminalInstead(remEnv string) {
	for _, q := range a.remEnvsState().asks {
		if q.RemEnv == remEnv {
			a.CancelRemEnvQuestion(q.Seq)
			break
		}
	}
	if a.RemEnvs.Link == nil {
		return
	}
	var t remenv.Target
	found := false
	if c := a.remEnvsState().connect; c != nil && c.Name == remEnv {
		t, found = c.Target, true
	}
	for _, h := range a.State.Settings.RemEnvs {
		if !found && h.Name == remEnv {
			t, found = h.Target, true
		}
	}
	if !found {
		return
	}
	prog, args, err := a.RemEnvs.Link.Terminal(t)
	if err != nil {
		return
	}
	words := []string{quoteWord(prog)}
	for _, w := range args {
		words = append(words, quoteWord(w))
	}
	_ = a.Dispatch(a.now(), core.NewTab{WorktreeID: a.State.ActiveWorktreeID, Kind: core.PaneShell, Title: "ssh " + remEnv, Command: strings.Join(words, " ")})
}

func quoteWord(w string) string {
	return "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
}

type reachWaitedKey struct{}

func reachWaited(ctx context.Context) bool {
	w, _ := ctx.Value(reachWaitedKey{}).(bool)
	return w
}

var errNoAnswerAfterWake = errors.New("its remote environment didn't answer after this Mac woke or its network changed")

var errGoneThere = errors.New("its terminal in the remote environment is gone: the remote environment or bento's server there started again")
