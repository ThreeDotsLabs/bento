package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/claudestore"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
)

type TerminalSignIn struct {
	AccessToken                     secrets.Value
	ExpiresAt                       time.Time
	RefreshToken                    secrets.Value
	Scopes                          []string
	SubscriptionType, RateLimitTier string
	AccountID                       string
	APIKey                          bool
	Place                           claudestore.Place
}

type KeySources interface {
	secrets.Sources
	Terminal(kind core.AgentKind) (TerminalSignIn, error)
	Renew(ctx context.Context, kind core.AgentKind, s TerminalSignIn) error
}

type keyBinding struct {
	account core.Account
	dir     string
	allowed bool
	proxy   bool
	net     tunnelRule
	test    bool
	given   secrets.Value
}

type keyEntry struct {
	value secrets.Value
	until time.Time
}

type keyCall struct {
	done  chan struct{}
	value secrets.Value
	err   error
}

type keys struct {
	mu          sync.Mutex
	panes       map[core.ID]keyBinding
	providers   map[core.ID]map[core.Provider]keyBinding
	cache       map[core.ID]keyEntry
	inflight    map[core.ID]*keyCall
	lastRenew   map[core.AgentKind]time.Time
	renewFailed map[core.AgentKind]renewFailed
	signIns     map[core.AgentKind]signInEntry
	signInMu    sync.Mutex
	failed      map[core.ID]keyTrouble
	taps        map[core.ID]*signInTap
	heldRenew   map[core.ID]time.Time
	last        map[core.ID]core.SignInLast
	signedAt    map[core.ID]time.Time
	ca          *agentCA
}

const (
	renewBefore = 10 * time.Minute
	renewEvery  = time.Minute
	terminalFor = 30 * time.Second
)

func (a *App) keySources() KeySources {
	if a.Accounts.Sources != nil {
		return a.Accounts.Sources
	}
	return macKeySources{macSources: macSources{shell: a.Shell, progs: a.programs(), fsys: a.Files, store: a.secrets()}, keychain: a.Accounts.ClaudeKeychain}
}

func (a *App) clock() time.Time {
	if a.Accounts.Now != nil {
		return a.Accounts.Now()
	}
	return a.now()
}

func (a *App) bindKey(paneID core.ID, b keyBinding) {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	if a.keys.panes == nil {
		a.keys.panes = map[core.ID]keyBinding{}
	}
	a.keys.panes[paneID] = b
}

func keyScript(fsys files.FS, sp core.Space, acc core.Account) (core.Script, bool) {
	if !acc.Project() || acc.Way != core.WayScript || len(acc.Sources) > 0 {
		return core.Script{}, false
	}
	for _, sc := range scriptsOf(fsys, sp) {
		if sc.Kind == core.ScriptAccountKey && sc.Name == acc.Name {
			return sc, true
		}
	}
	return core.Script{Kind: core.ScriptAccountKey, Name: acc.Name, Key: "accounts." + acc.Name, Text: acc.Value}, true
}

func (a *App) keyScriptAllowed(paneID core.ID, sp core.Space, acc core.Account) bool {
	sc, ok := keyScript(a.Files, sp, acc)
	if !ok {
		return true
	}
	if a.scriptAllowed(sp, sc) {
		return true
	}
	now := a.clock()
	ask := a.withScript(now, sp, sc, "An agent's start", "", func(now time.Time, run bool) {
		if !run {
			return
		}
		a.keys.mu.Lock()
		defer a.keys.mu.Unlock()
		if b, ok := a.keys.panes[paneID]; ok && b.account.ID == acc.ID {
			b.allowed = true
			a.keys.panes[paneID] = b
		}
	})
	if ask != "" {
		a.apply(now, core.ScriptAskHolds{AskID: ask, PaneID: paneID})
	}
	return false
}

func (a *App) moveKey(now time.Time, paneID core.ID) {
	_, _, p, ok := a.State.Pane(paneID)
	if !ok {
		return
	}
	acc, ok := a.State.Account(p.AccountRan)
	if !ok {
		return
	}
	a.keys.mu.Lock()
	b, bound := a.keys.panes[paneID]
	if bound && b.proxy {
		b.account = acc
		a.keys.panes[paneID] = b
	}
	a.keys.mu.Unlock()
	if bound && b.proxy {
		return
	}
	if _, running := a.sessions[paneID]; running {
		a.startAgent(now, paneID, true)
	}
}

func (a *App) rebindAccounts() {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	for id, b := range a.keys.panes {
		if b.test || !b.proxy {
			continue
		}
		acc, ok := a.State.Account(b.account.ID)
		if !ok || sameAccount(acc, b.account) {
			continue
		}
		b.account = acc
		a.keys.panes[id] = b
		delete(a.keys.cache, acc.ID)
	}
	for _, bs := range a.keys.providers {
		for p, b := range bs {
			acc, ok := a.State.Account(b.account.ID)
			if !ok || sameAccount(acc, b.account) {
				continue
			}
			b.account = acc
			bs[p] = b
			delete(a.keys.cache, acc.ID)
		}
	}
}

func (a *App) unbindKey(paneID core.ID) {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	delete(a.keys.panes, paneID)
}

func (a *App) unbindPane(paneID core.ID) {
	a.unbindKey(paneID)
	a.unbindProviders(paneID)
}

func (a *App) keyFor(ctx context.Context, paneID core.ID) (string, error) {
	a.keys.mu.Lock()
	b, ok := a.keys.panes[paneID]
	a.keys.mu.Unlock()
	if !ok {
		return "", errors.New("this tab has no account from bento: restart it")
	}
	if b.proxy {
		return proxyStandIn, nil
	}
	v, err := a.accountKey(ctx, b, false)
	if err != nil {
		return "", err
	}
	return v.Reveal(), nil
}

func (a *App) accountKey(ctx context.Context, b keyBinding, fresh bool) (secrets.Value, error) {
	acc := b.account
	now := a.clock()
	a.keys.mu.Lock()
	if e, ok := a.keys.cache[acc.ID]; ok && !fresh && now.Before(e.until) {
		a.keys.mu.Unlock()
		return e.value, nil
	}
	if c, ok := a.keys.inflight[acc.ID]; ok {
		a.keys.mu.Unlock()
		select {
		case <-c.done:
			return c.value, c.err
		case <-ctx.Done():
			return secrets.Value{}, ctx.Err()
		}
	}
	c := &keyCall{done: make(chan struct{})}
	if a.keys.inflight == nil {
		a.keys.inflight = map[core.ID]*keyCall{}
	}
	a.keys.inflight[acc.ID] = c
	a.keys.mu.Unlock()

	c.value, c.err = a.fetchKey(ctx, b)
	a.keys.mu.Lock()
	delete(a.keys.inflight, acc.ID)
	if c.err == nil {
		if a.keys.cache == nil {
			a.keys.cache = map[core.ID]keyEntry{}
		}
		until := a.keyUntil(acc, now)
		if acc.Way == core.WayBrowser {
			if h, ok := a.heldSignInOf(acc.ID); ok && !h.expires().IsZero() && h.expires().Add(-renewBefore).Before(until) {
				until = h.expires().Add(-renewBefore)
			}
		}
		a.keys.cache[acc.ID] = keyEntry{value: c.value, until: until}
	}
	a.keys.mu.Unlock()
	close(c.done)
	return c.value, c.err
}

func (a *App) keyUntil(acc core.Account, now time.Time) time.Time {
	switch {
	case acc.Way == core.WayTerminal:
		return now.Add(terminalFor)
	case acc.KeepMinutes() == core.KeepUntilQuit:
		return now.Add(100 * 365 * 24 * time.Hour)
	}
	return now.Add(time.Duration(acc.KeepMinutes()) * time.Minute)
}

func (a *App) forgetKey(id core.ID) {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	delete(a.keys.cache, id)
}

var errNoScript = errors.New("its key script waits for your answer: Run Once or Always (Settings › Runs on your Mac)")

func (a *App) fetchKey(ctx context.Context, b keyBinding) (secrets.Value, error) {
	acc := b.account
	src := a.keySources()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	var raw string
	var err error
	switch acc.Way {
	case core.WayTerminal:
		return a.terminalKey(ctx, acc.Agent)
	case core.WayBrowser, core.WayPaste:
		raw, err = a.accountTokens().Get(acc.ID)
		if err != nil {
			err = analytics.WrapFailure(err, func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.SignInUnreadable++ })
		}
		if err == nil && raw == "" {
			err = analytics.WrapFailure(signInMissing("bento holds no sign-in for it"), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.BentoSignInMissing++ })
		}
		if err == nil {
			return a.heldKey(ctx, acc, readHeld(raw))
		}
	case core.WayEnv:
		raw, err = src.Env(ctx, acc.Value)
		if err == nil && strings.TrimSpace(raw) == "" {
			err = analytics.WrapFailure(fmt.Errorf("$%s is empty in your login shell (a line in ~/.zshrc alone isn't read there: use ~/.zprofile)", acc.Value), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.VariableEmpty++ })
		}
	case core.WayFile:
		raw, err = src.File(acc.Value)
	case core.WayScript:
		if len(acc.Sources) > 0 {
			return a.legacyKey(ctx, b)
		}
		if acc.Project() && !b.allowed {
			return secrets.Value{}, errNoScript
		}
		raw, err = src.Command(ctx, b.dir, acc.Value)
		if err == nil && strings.TrimSpace(raw) == "" {
			err = analytics.NewFailure("the script printed nothing", func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.ScriptPrintedNothing++ })
		}
	default:
		err = fmt.Errorf("unknown way to a key %q", acc.Way)
	}
	if err != nil {
		return secrets.Value{}, keepFault(errors.New(firstLine(err.Error())), err)
	}
	return secrets.NewValue(strings.TrimSpace(raw)), nil
}

func (a *App) legacyKey(ctx context.Context, b keyBinding) (secrets.Value, error) {
	sec := core.Secret{Name: b.account.KeyVariable(), Sources: b.account.Sources}
	approved := func(string) bool { return b.allowed }
	r := &secrets.Resolver{Sources: a.keySources()}
	v, st := r.Resolve(ctx, b.account.SpaceID, b.dir, sec, approved, true)
	if v.Empty() {
		return v, errors.New(firstLine(st.Err))
	}
	return v, nil
}

func (a *App) terminalKey(ctx context.Context, kind core.AgentKind) (secrets.Value, error) {
	si, err := a.terminalSignIn(ctx, kind)
	return si.AccessToken, err
}

func (a *App) terminalSignIn(ctx context.Context, kind core.AgentKind) (TerminalSignIn, error) {
	src := a.keySources()
	si, err := src.Terminal(kind)
	if err != nil {
		if _, named := analytics.FailureOf(err); !named {
			err = analytics.WrapFailure(err, func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.SignInUnreadable++ })
		}
		return TerminalSignIn{}, keepFault(keepRead(signInMissing(firstLine(err.Error())), err), err)
	}
	now := a.clock()
	var failed *renewFailed
	if !si.ExpiresAt.IsZero() && si.ExpiresAt.Sub(now) < renewBefore && !si.RefreshToken.Empty() {
		a.keys.mu.Lock()
		last := a.keys.lastRenew[kind]
		due := now.Sub(last) >= renewEvery
		if due {
			if a.keys.lastRenew == nil {
				a.keys.lastRenew = map[core.AgentKind]time.Time{}
			}
			a.keys.lastRenew[kind] = now
		} else if f, ok := a.keys.renewFailed[kind]; ok {
			failed = &f
		}
		a.keys.mu.Unlock()
		if due {
			renewErr := src.Renew(ctx, kind, si)
			if again, err := src.Terminal(kind); err == nil {
				si = again
			}
			a.keys.mu.Lock()
			delete(a.keys.renewFailed, kind)
			if renewErr != nil {
				line := strings.TrimPrefix(firstLine(renewErr.Error()), "Claude Code couldn't renew its sign-in: ")
				failed = &renewFailed{line: line, again: now.Add(renewEvery)}
				if a.keys.renewFailed == nil {
					a.keys.renewFailed = map[core.AgentKind]renewFailed{}
				}
				a.keys.renewFailed[kind] = *failed
			}
			a.keys.mu.Unlock()
		}
	}
	if si.AccessToken.Empty() {
		return TerminalSignIn{}, analytics.WrapFailure(signInMissing(kind.Display()+" isn't signed in on this Mac"), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.SignInMissing++ })
	}
	if !si.ExpiresAt.IsZero() && !now.Before(si.ExpiresAt) && failed != nil && kind.Name() == string(core.AgentClaude) {
		f := *failed
		f.place = si.Place
		return TerminalSignIn{}, analytics.WrapFailure(keepRead(signInMissing("bento couldn't renew This Mac's sign-in: "+f.line), &f), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.SignInExpired++ })
	}
	if !si.ExpiresAt.IsZero() && !now.Before(si.ExpiresAt) {
		return TerminalSignIn{}, analytics.WrapFailure(keepRead(signInMissing("the sign-in of "+kind.Display()+" on this Mac ran out"), &ranOut{at: si.ExpiresAt, place: si.Place}), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.SignInExpired++ })
	}
	return si, nil
}

func (a *App) handOverKey(paneID core.ID, kind core.AgentKind, sp core.Space, onMac, resume bool) (agent.AccountKey, core.Account) {
	if kind.Name() == core.AgentOpencode.Name() {
		return a.opencodeKeys(paneID, sp)
	}
	a.unbindProviders(paneID)
	acc, src, ok := a.State.AccountFor(paneID, kind)
	if _, _, p, found := a.State.Pane(paneID); found && resume && p.AccountRan != "" && src == core.AccountFromDefault {
		if ran, known := a.State.Account(p.AccountRan); known && ran.Agent.Name() == kind.Name() {
			acc, ok = ran, true
		}
	}
	if ok {
		a.apply(a.clock(), core.SetPaneAccountRan{PaneID: paneID, ID: acc.ID, Resume: resume})
	}
	if !ok {
		a.unbindKey(paneID)
		return agent.AccountKey{}, acc
	}
	if kind.Name() == string(core.AgentCodex) {
		return a.codexKey(paneID, acc, sp), acc
	}
	k, bind, proxied := a.claudeKeyFor(acc, kind, onMac)
	if !bind {
		a.unbindKey(paneID)
		return k, acc
	}
	a.bindKey(paneID, keyBinding{account: acc, dir: expandPath(a.Files, sp.Path), allowed: a.keyScriptAllowed(paneID, sp, acc), proxy: proxied})
	return k, acc
}

func (a *App) claudeKeyFor(acc core.Account, kind core.AgentKind, onMac bool) (k agent.AccountKey, bind, proxied bool) {
	claude := kind.Name() == string(core.AgentClaude)
	if acc.Way == core.WayTerminal && onMac && acc.OwnSignIn {
		k := agent.AccountKey{Env: kvEnv(acc.Gets)}
		if claude {
			k.Env = append(slices.Clone(noOwnLogin), k.Env...)
		}
		return k, false, false
	}
	proxied = claude
	k = agent.AccountKey{KeepMinutes: acc.KeepMinutes(), Env: accountEnv(acc)}
	if claude {
		k.Env = append(slices.Clone(noOwnLogin), k.Env...)
	}
	switch {
	case proxied:
		k.Proxy = true
		k.Gateway = acc.Kind == core.AccountGateway
		k.Env = append(a.proxyEnv(acc), kvEnv(acc.Gets)...)
		k.CAPath = a.agentCA().CertPath()
		k.Ask = acc.Kind == core.AccountAPIKey
		k.KeepMinutes = -1
	case !acc.KeyAsked() || !claude:
		k.Variable = acc.KeyVariable()
	default:
		k.Ask = true
	}
	if claude {
		for _, v := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"} {
			if v != k.Variable {
				k.Clear = append(k.Clear, v)
			}
		}
	}
	if k.Proxy && !k.Gateway {
		k.Clear = append(k.Clear, "ANTHROPIC_BASE_URL")
	}
	return k, true, proxied
}

func accountEnv(acc core.Account) []string {
	var env []string
	if acc.Kind == core.AccountGateway && acc.Agent.Name() == string(core.AgentClaude) {
		env = append(env, "ANTHROPIC_BASE_URL="+acc.Gateway.URL)
		for _, m := range [][2]string{{"ANTHROPIC_DEFAULT_OPUS_MODEL", acc.Gateway.Opus}, {"ANTHROPIC_DEFAULT_SONNET_MODEL", acc.Gateway.Sonnet}, {"ANTHROPIC_DEFAULT_HAIKU_MODEL", acc.Gateway.Haiku}} {
			if m[1] != "" {
				env = append(env, m[0]+"="+m[1])
			}
		}
	}
	return append(env, kvEnv(acc.Gets)...)
}

func kvEnv(kvs []core.KeyValue) []string {
	var env []string
	for _, kv := range kvs {
		env = append(env, kv.Key+"="+kv.Value)
	}
	return env
}

type macKeySources struct {
	macSources
	keychain claudestore.Keychain
}

type claudeCredentials struct {
	OAuth *struct {
		AccessToken      string   `json:"accessToken"`
		RefreshToken     string   `json:"refreshToken"`
		ExpiresAt        float64  `json:"expiresAt"`
		Scopes           []string `json:"scopes"`
		SubscriptionType string   `json:"subscriptionType"`
		RateLimitTier    string   `json:"rateLimitTier"`
	} `json:"claudeAiOauth"`
}

func (m macKeySources) Terminal(kind core.AgentKind) (TerminalSignIn, error) {
	if kind.Name() != string(core.AgentClaude) {
		return TerminalSignIn{}, fmt.Errorf("bento can't hand %s's own sign-in to a sandbox yet", kind.Display())
	}
	read, err := m.claudeStore().Read()
	if err != nil {
		return TerminalSignIn{}, storeReadError(err)
	}
	si, err := parseClaudeCredentials(read.JSON)
	si.Place = read.Place
	return si, err
}

func (m macKeySources) claudeStore() claudestore.Store {
	kc := m.keychain
	if kc == nil && runtime.GOOS == "darwin" {
		kc = claudestore.Security{Run: m.progs.Spawn}
	}
	return claudestore.Store{Files: m.fsys, Keychain: kc}
}

func storeReadError(err error) error {
	count := func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.SignInUnreadable++ }
	if claudestore.KindOf(err) == claudestore.NoItem {
		count = func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.SignInMissing++ }
	}
	return analytics.WrapFailure(keepRead(signInMissing(err.Error()), err), count)
}

func parseClaudeCredentials(b []byte) (TerminalSignIn, error) {
	var c claudeCredentials
	if err := json.Unmarshal(b, &c); err != nil || c.OAuth == nil {
		return TerminalSignIn{}, analytics.WrapFailure(signInMissing("Claude Code's sign-in on this Mac doesn't read"), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.SignInUnreadable++ })
	}
	si := TerminalSignIn{
		AccessToken:      secrets.NewValue(strings.TrimSpace(c.OAuth.AccessToken)),
		RefreshToken:     secrets.NewValue(strings.TrimSpace(c.OAuth.RefreshToken)),
		Scopes:           c.OAuth.Scopes,
		SubscriptionType: c.OAuth.SubscriptionType,
		RateLimitTier:    c.OAuth.RateLimitTier,
	}
	if c.OAuth.ExpiresAt > 0 {
		si.ExpiresAt = time.UnixMilli(int64(c.OAuth.ExpiresAt))
	}
	return si, nil
}

func (m macKeySources) Renew(ctx context.Context, kind core.AgentKind, s TerminalSignIn) error {
	if kind.Name() != string(core.AgentClaude) || s.RefreshToken.Empty() {
		return errors.New("nothing to renew")
	}
	cmd := m.progs.Command(ctx, agent.ResolveClaude(m.fsys), "auth", "login")
	cmd.Env = append(m.fsys.Environ(), "CLAUDE_CODE_OAUTH_REFRESH_TOKEN="+s.RefreshToken.Reveal(), "CLAUDE_CODE_OAUTH_SCOPES="+strings.Join(s.Scopes, " "))
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		return errors.New("Claude Code couldn't renew its sign-in: " + cmp.Or(strings.TrimSpace(firstLine(string(out))), err.Error()))
	}
	return nil
}
