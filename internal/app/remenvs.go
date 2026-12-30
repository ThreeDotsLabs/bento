package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type RemEnvsConfig struct {
	Link          remenv.Link
	Wakes         func(ctx context.Context) <-chan struct{}
	Carried       func(arch string) (remenv.Build, error)
	MinGlibc      string
	MacName       string
	SSHConfig     func() ([]remenv.ConfigHost, error)
	CodexSignIn   func(ctx context.Context) ([]byte, error)
	RevokeChatGPT func(ctx context.Context, refresh string) error
	Tokens        RemEnvTokens
	Git           git.Opener
	MeasureLink   func(ctx context.Context, h core.RemEnv) (up, down float64, err error)
	RecheckEvery  time.Duration
	LookEvery     time.Duration

	run *remEnvsRun
}

type RemEnvTokens interface {
	Get(install string) (string, error)
	Set(install, token string) error
}

type remEnvsRun struct {
	folders                 map[remEnvFolderKey]remenv.FolderCheck
	folderChange            map[core.ID]remenv.FolderChange
	linkUp                  map[core.ID]bool
	fullAt, triedAt, backAt map[core.ID]time.Time
	lightReading            map[core.ID]bool
	answers                 map[core.ID]int
	updateWaits             map[core.ID]*remEnvUpdateWait
	waits                   remEnvWaits
	reach                   *reachRuns
	reachOnce               sync.Once
	cancelled               map[core.ID]*cancelledStart
	statesMu                sync.Mutex
	states                  map[core.ID]*remenv.StateBox
	mcpNames                []string
	mcpNamesAt              time.Time
	mcpReading              bool
	copies                  remEnvCopies
	macDisk                 macDisk
	verified                map[core.ID]remenv.Isolation
	verifyRuns              map[core.ID]remEnvVerifyRun
	verifyGen               int
	firstUpdates            map[core.ID]*remEnvFirstUpdate
	choreRetry              map[core.ID]func()
	removeAnyway            map[core.ID]serverAnyway
	serverAsks              map[core.ID]core.ServerRemoveAsk
	serverAskSeq            int
	serverRemovalWaits      map[core.ID][]serverRemovalWait
	serverAccepted          map[core.ID]map[string]bool
	serverPast              map[core.ID]string
	serverCancelled         map[core.ID]bool
	serverHeld              map[core.ID]*quitHeld
	conversations           map[core.ID]*core.RemEnvConversations
	goneThere               map[core.ID]map[core.ID]bool
	serverAskAgain          map[core.ID]map[core.ID]bool
	prompts                 map[core.ID]*convPrompts
	imageBuilds             map[core.ID]chan struct{}
	shellStopped            map[core.ID]bool
	hooksSaid               map[core.ID]bool
	agentTools              remEnvAgentTools
	links                   linkChecks
	ownAsks                 remEnvOwnAsks
	mu                      sync.Mutex
	connect                 *remenv.Connecting
	stopConnect             context.CancelFunc
	stoppedConnect          *remenv.Connecting
	asks                    []*remEnvQuestion
	lastAsk                 int
	setups                  map[core.ID]*setupRun
	live                    map[core.ID]*remenv.Live
	config                  []remenv.ConfigHost
	reading                 bool
	read                    bool
	carried                 map[string]remEnvCarried
	tokens                  map[string]string
	removing                map[core.ID]string
	terms                   map[core.ID]*term.Session
	blocks                  remEnvBlocks
	caps                    map[core.ID][]string
	bytes                   map[core.ID]int64
	ahead                   map[string]aheadCopy
	moves                   map[core.ID]*moveEstimate
	forkCode                map[string]string
	capped                  map[core.ID]map[string]string
	termBytes               map[core.ID]map[string]int64
	fronts                  map[string]remEnvFront
	remote                  map[core.ID]string
	paneTerms               map[core.ID]remEnvPaneTerm
	agentCfg                map[core.ID]string
	ranGuess                map[core.ID]core.AgentKind
	guessing                map[core.ID]bool
	keySums                 map[string][32]byte
	keyGone                 map[string]bool
	stands                  map[string]bool
	watches                 map[remEnvWatchKey]*remEnvWatching
	watchGone               map[core.ID]bool
	allowSent               map[core.ID]remenv.Allowance
	noType                  map[core.ID]bool
	copying                 bool
	copyMu                  sync.Mutex
	copiedAt                time.Time
	settled                 map[string]settledCopy
	chores                  map[core.ID]*remEnvChoreRun
}

type remEnvPaneTerm struct {
	remEnv core.ID
	term   string
	joined bool
}

type remEnvCarried struct {
	b   remenv.Build
	err error
}

type remEnvAnswer struct {
	answer string
	ok     bool
}

func (a *App) remEnvsState() *remEnvsRun {
	if a.RemEnvs.run == nil {
		a.RemEnvs.run = &remEnvsRun{folders: map[remEnvFolderKey]remenv.FolderCheck{}, folderChange: map[core.ID]remenv.FolderChange{}, setups: map[core.ID]*setupRun{}, live: map[core.ID]*remenv.Live{}, carried: map[string]remEnvCarried{}, tokens: map[string]string{}, removing: map[core.ID]string{}, terms: map[core.ID]*term.Session{}, caps: map[core.ID][]string{}, bytes: map[core.ID]int64{}, remote: map[core.ID]string{}, paneTerms: map[core.ID]remEnvPaneTerm{}, agentCfg: map[core.ID]string{}, ranGuess: map[core.ID]core.AgentKind{}, guessing: map[core.ID]bool{}, noType: map[core.ID]bool{}, linkUp: map[core.ID]bool{}, fullAt: map[core.ID]time.Time{}, triedAt: map[core.ID]time.Time{}, backAt: map[core.ID]time.Time{}, answers: map[core.ID]int{}, lightReading: map[core.ID]bool{}}
	}
	return a.RemEnvs.run
}

func (a *App) RemEnvCarried(arch string) remenv.Carried {
	h := a.remEnvsState()
	h.mu.Lock()
	c, ok := h.carried[arch]
	h.mu.Unlock()
	if !ok {
		if a.RemEnvs.Carried == nil {
			c.err = errors.New("this build of bento carries no server for remote environments")
		} else {
			c.b, c.err = a.RemEnvs.Carried(arch)
		}
		h.mu.Lock()
		h.carried[arch] = c
		h.mu.Unlock()
	}
	out := remenv.Carried{Revision: c.b.Revision, Size: int64(len(c.b.Program)), Signed: c.b.Signed, MinGlibc: a.RemEnvs.MinGlibc, Version: c.b.Version, SHA256: c.b.SHA256, ServerVersion: c.b.ServerVersion}
	if c.err != nil {
		out.Missing = c.err.Error()
	}
	return out
}

func (a *App) RemEnvConnecting() (remenv.Connecting, bool) {
	h := a.remEnvsState()
	if h.connect == nil {
		return remenv.Connecting{}, false
	}
	return *h.connect, true
}

func (a *App) ConnectRemEnv(name string, t remenv.Target) { a.connectRemEnv(name, t, nil) }

func (a *App) connectRemEnv(name string, t remenv.Target, done func(core.ID, error)) {
	if done == nil {
		done = func(core.ID, error) {}
	}
	actor, told := cmp.Or(a.actor, analytics.You), done
	done = func(id core.ID, err error) {
		a.countRemEnvAdded(actor, err)
		told(id, err)
	}
	h := a.remEnvsState()
	name = strings.TrimSpace(name)
	if name == "" {
		name = t.Dest
	}
	if err := t.Validate(); err != nil {
		h.connect = &remenv.Connecting{Name: name, Target: t, Problem: errWords(err)}
		done("", err)
		return
	}
	if a.RemEnvs.Link == nil {
		h.connect = &remenv.Connecting{Name: name, Target: t, Problem: "This build of bento doesn't include ssh."}
		done("", errors.New(h.connect.Problem))
		return
	}
	if h.connect != nil && h.connect.Running {
		done("", errors.New("bento is connecting to "+h.connect.Name+" already: one remote environment at a time"))
		return
	}
	link, now := a.RemEnvs.Link, a.now()
	c := &remenv.Connecting{Name: name, Target: t, Running: true, Since: now, Typical: a.usual().Typical(usualConnectPlace(name), usualConnect), Forecast: a.usual().Forecast(usualConnectPlace(name), usualConnect, now)}
	h.connect = c
	ctx, cancel := context.WithCancel(context.Background())
	h.stopConnect = cancel
	late := false
	var limit *time.Timer
	limit = time.AfterFunc(remEnvLookWait, func() {
		a.post(func() {
			if h.connect != c || !c.Running {
				return
			}
			if h.asksFor(name) {
				limit.Reset(remEnvLookWait)
				return
			}
			late = true
			cancel()
		})
	})
	a.background(func() {
		defer cancel()
		f, err := link.Look(ctx, name, t, now)
		a.post(func() {
			limit.Stop()
			if h.stoppedConnect == c {
				h.stoppedConnect = nil
				done("", errors.New("the connection to "+name+" was cancelled in Add a Remote Environment before ssh answered. Nothing was added"))
				return
			}
			if h.connect != c {
				done("", errors.New("another connection took its place"))
				return
			}
			c.Running = false
			h.stopConnect = nil
			var ce *remenv.ConnectError
			var ke *remenv.ChangedKeyError
			switch {
			case late && err != nil:
				c.Sentence = "ssh didn't answer in " + remEnvLookWaitWords + "."
				if errors.As(err, &ce) {
					c.Output = ce.Output
				}
				done("", fmt.Errorf("%s didn't answer in %s. Nothing was added%s", name, remEnvLookWaitWords, a.localNetworkSays(t, c.Sentence)))
				return
			case errors.As(err, &ke):
				c.ChangedKey = ke
				done("", fmt.Errorf("%s's key changed: ssh refused to connect, and bento offers no way past it. %s", name, ke.RemoveLine()))
				return
			case errors.As(err, &ce):
				c.Sentence, c.Output = ce.Sentence, ce.Output
				done("", errors.New(remEnvSSHRefused(name, ce.Sentence)+a.localNetworkSays(t, ce.Sentence)))
				return
			case err != nil:
				c.Problem = errWords(err)
				done("", err)
				return
			}
			if len(c.Asked) == 0 {
				a.usual().Add(usualConnectPlace(name), usualConnect, a.now().Sub(now), a.now())
			}
			f.Way = remenv.WayOf(c.Asked)
			if prev, ok := a.State.RemEnvByInstall(f.Server.InstallID); ok {
				c.Problem = "This is " + prev.Name + ", already added"
				done("", errors.New(c.Problem))
				return
			}
			if err := a.Dispatch(a.now(), core.AddRemEnv{Name: name, Target: t, Facts: f, InstallID: f.Server.InstallID, At: a.now(), Open: true}); err != nil {
				c.Problem = errWords(err)
				done("", err)
				return
			}
			h.connect = nil
			if added, ok := a.State.RemEnvByName(name); ok {
				done(added.ID, nil)
				return
			}
			done("", errors.New("the remote environment was not added"))
		})
	})
}

const usualConnect = "connect"

func usualConnectPlace(name string) string { return "ssh:" + name }

func (h *remEnvsRun) asksFor(remEnv string) bool {
	for _, q := range h.asks {
		if q.RemEnv == remEnv {
			return true
		}
	}
	return false
}

const (
	remEnvLookWait      = 2 * time.Minute
	remEnvLookWaitWords = "2 minutes"
)

func (a *App) CancelRemEnvConnect() {
	h := a.remEnvsState()
	c := h.connect
	if c == nil || !c.Running {
		return
	}
	if h.stopConnect != nil {
		h.stopConnect()
		h.stopConnect = nil
	}
	h.stoppedConnect, h.connect = c, nil
	kept := h.asks[:0]
	for _, q := range h.asks {
		if q.RemEnv == c.Name {
			q.answer <- remEnvAnswer{}
			continue
		}
		kept = append(kept, q)
	}
	h.asks = kept
}

func (a *App) ForgetRemEnvConnect() {
	h := a.remEnvsState()
	if h.connect != nil && !h.connect.Running {
		h.connect = nil
	}
}

func (a *App) Ask(ctx context.Context, remEnv, prompt string) (string, error) {
	h := a.remEnvsState()
	h.mu.Lock()
	h.lastAsk++
	q := &remEnvQuestion{Question: remenv.Question{RemEnv: remEnv, Prompt: remenv.CleanPrompt(prompt), Seq: h.lastAsk}, answer: make(chan remEnvAnswer, 1)}
	h.mu.Unlock()
	a.post(func() {
		h.asks = append(h.asks, q)
		if c := h.connect; c != nil && c.Running && c.Name == remEnv {
			c.Asked = append(c.Asked, q.Kind())
		}
	})
	select {
	case <-ctx.Done():
		a.post(func() { h.dropAsk(q) })
		return "", ctx.Err()
	case ans := <-q.answer:
		if !ans.ok {
			return "", errors.New("cancelled in bento's sheet")
		}
		return ans.answer, nil
	}
}

type remEnvQuestion struct {
	remenv.Question
	answer chan remEnvAnswer
}

func (h *remEnvsRun) dropAsk(q *remEnvQuestion) {
	for i, x := range h.asks {
		if x == q {
			h.asks = append(h.asks[:i], h.asks[i+1:]...)
			return
		}
	}
}

func (a *App) RemEnvAsks() (remenv.Question, bool) {
	h := a.remEnvsState()
	if len(h.asks) == 0 {
		return remenv.Question{}, false
	}
	return h.asks[0].Question, true
}

func (a *App) AnswerRemEnvQuestion(seq int, answer string) { a.endQuestion(seq, answer, true) }

func (a *App) CancelRemEnvQuestion(seq int) { a.endQuestion(seq, "", false) }

func (a *App) endQuestion(seq int, answer string, ok bool) {
	h := a.remEnvsState()
	for i, q := range h.asks {
		if q.Seq == seq {
			h.asks = append(h.asks[:i], h.asks[i+1:]...)
			q.answer <- remEnvAnswer{answer: answer, ok: ok}
			return
		}
	}
}

func (a *App) SSHConfigHosts() ([]remenv.ConfigHost, bool) {
	h := a.remEnvsState()
	return h.config, h.read
}

func (a *App) RefreshSSHConfig() {
	h := a.remEnvsState()
	if h.reading || a.RemEnvs.SSHConfig == nil {
		h.read = a.RemEnvs.SSHConfig == nil
		return
	}
	h.reading = true
	read := a.RemEnvs.SSHConfig
	a.background(func() {
		list, err := read()
		a.post(func() {
			h.reading, h.read = false, true
			if err == nil {
				h.config = list
			}
		})
	})
}

func (a *App) RemoveRemEnvFromBento(id core.ID) { a.RemoveRemEnvWith(id, false) }

func (a *App) RemoveRemEnvWith(id core.ID, withWorktrees bool) {
	h, ok := a.State.RemEnv(id)
	if !ok {
		return
	}
	if err := a.Dispatch(a.now(), core.RemoveRemEnv{ID: id, WithWorktrees: withWorktrees}); err != nil {
		return
	}
	a.Analytics.CountBy(cmp.Or(a.actor, analytics.You), func(u *reportpb.Usage) { u.RemoteEnvironments.RemoteEnvironmentsRemoved++ })
	a.remEnvRemoved(core.RemEnvRemoved{ID: id, RemEnv: h})
}

func (a *App) SetUpRemEnv(id core.ID, ch remenv.Choice) {
	now := a.now()
	if err := a.Dispatch(now, core.SetUpRemEnv{ID: id, Choice: ch}); err != nil {
		return
	}
	a.startSetup(now, id)
}

func (a *App) NotNowRemEnv(id core.ID) {
	if s := a.remEnvsState().setups[id]; s != nil {
		s.cancel()
	}
	_ = a.Dispatch(a.now(), core.NotNowRemEnv{ID: id})
}

func (a *App) remEnvRemoved(ev core.RemEnvRemoved) {
	a.stopRemEnvLang(ev.ID)
	a.stopRemEnvStreams(ev.ID)
	a.stopRemEnvWatches(ev.ID)
	a.reachForget(ev.ID)
	h := a.remEnvsState()
	delete(h.live, ev.ID)
	delete(h.serverAsks, ev.ID)
	a.serverRemovalEnded(ev.ID, errors.New("the remote environment left bento before its server was removed: nothing was removed"))
	delete(h.linkUp, ev.ID)
	delete(h.fullAt, ev.ID)
	delete(h.triedAt, ev.ID)
	delete(h.backAt, ev.ID)
	a.forgetLinkSpeeds(ev.ID)
	if s := h.setups[ev.ID]; s != nil {
		s.cancel()
		delete(h.setups, ev.ID)
	}
	a.stopRemEnvTerminal(ev.RemEnv)
	a.endRemEnvSessions(func(remEnv core.ID) bool { return remEnv == ev.ID })
	for pane, pt := range h.paneTerms {
		if pt.remEnv == ev.ID {
			a.closeRemEnvPaneTermOn(ev.RemEnv, pane)
		}
	}
	key := string(ev.RemEnv.ID)
	tokens := a.remEnvTokens()
	a.background(func() { _ = tokens.Set(key, "") })
	delete(h.tokens, key)
	if link := a.RemEnvs.Link; link != nil {
		t := ev.RemEnv.Target
		a.background(func() { link.Close(context.Background(), t) })
	}
}

func (a *App) endRemEnvSessions(on func(core.ID) bool) {
	for id := range a.sessions.each() {
		if _, wt, _, ok := a.State.Pane(id); ok && wt.RemEnv != "" && on(wt.RemEnv) {
			a.closeSession(id)
		}
	}
}

func fmtMB(n int64) string { return remenv.MB(n) }

func sentWords(s remenv.Sent) string {
	return fmt.Sprintf("sending %s of %s", strings.TrimSuffix(fmtMB(s.Sent), " MB"), fmtMB(s.Total))
}

func (a *App) remEnvTokens() RemEnvTokens {
	if a.RemEnvs.Tokens != nil {
		return a.RemEnvs.Tokens
	}
	return keychainRemEnvTokens{a.secrets()}
}

const remEnvTokenService = "bento remote environment sign-in"

type keychainRemEnvTokens struct{ s secretStore }

func (k keychainRemEnvTokens) Get(remEnv string) (string, error) {
	if remEnv == "" {
		return "", errors.New("no remote environment to look a sign-in up for")
	}
	return k.s.find(remEnvTokenService, remEnv)
}

func (k keychainRemEnvTokens) Set(remEnv, token string) error {
	if remEnv == "" {
		return errors.New("no remote environment to keep a sign-in for")
	}
	if token == "" {
		return k.s.remove(remEnvTokenService, remEnv)
	}
	return k.s.add(remEnvTokenService, remEnv, token)
}

func remEnvSSHRefused(name, sentence string) string {
	sentence = strings.TrimSuffix(sentence, ".")
	if strings.HasPrefix(sentence, "ssh ended ") {
		return name + " didn't answer; " + sentence + ". Nothing was added"
	}
	return name + " didn't answer; ssh said: " + sentence + ". Nothing was added"
}
