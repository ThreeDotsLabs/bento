package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type TerminalSignIn struct {
	AccessToken      secrets.Value
	ExpiresAt        time.Time
	RefreshToken     secrets.Value
	SubscriptionType string
	AccountID        string
	APIKey           bool
}

type KeySources interface {
	secrets.Sources
	Terminal(kind core.AgentKind) (TerminalSignIn, error)
}

type keyBinding struct {
	account core.Account
	dir     string
	agents  secrets.Agents
	allowed bool
	refused error
	proxy   bool
	net     tunnelRule
	passive bool
	test    bool
	ask     bool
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
	mu             sync.Mutex
	panes          map[core.ID]keyBinding
	providers      map[core.ID]map[core.Provider]keyBinding
	tunnels        map[core.ID]tunnelRule
	carried        map[core.ID][]string
	cache          map[core.ID]keyEntry
	inflight       map[core.ID]*keyCall
	signIns        map[core.AgentKind]signInEntry
	signInMu       sync.Mutex
	carriedSignIns agent.CarriedSignIns
	terminalSeen   map[core.AgentKind][32]byte
	terminalGen    int
	failed         map[core.ID]keyTrouble
	ca             *agentCA
}

const (
	renewBefore = 10 * time.Minute
	terminalFor = 30 * time.Second
)

func (a *App) keySources() KeySources {
	if a.Accounts.Sources != nil {
		return a.Accounts.Sources
	}
	return macKeySources{macSources: macSources{shell: a.Shell, progs: a.programs(), fsys: a.Files, store: a.secrets()}}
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
	return core.Script{Kind: core.ScriptAccountKey, Name: acc.Name, Key: spacefile.JoinPath("accounts", acc.Name), Text: acc.Value}, true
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
	swaps := bound && b.proxy && !b.passive && !bindsPassively(acc, acc.Agent, a.paneRunsIn(paneID))
	if swaps {
		b.account = acc
		a.keys.panes[paneID] = b
	}
	a.keys.mu.Unlock()
	if swaps {
		return
	}
	if _, running := a.sessions.lookup(paneID); running && a.State.MoveRefusesRestart(paneID, now) == "" {
		a.startAgent(now, paneID, true)
	}
}

func (a *App) rebindAccounts() {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	for id, b := range a.keys.panes {
		if b.test || b.ask || !b.proxy {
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

func (a *App) liftRefusals() {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	lift := func(b keyBinding) (keyBinding, bool) {
		if b.refused == nil {
			return b, false
		}
		acc, ok := a.State.Account(b.account.ID)
		if !ok || a.accountRefused(acc) != nil {
			return b, false
		}
		b.refused = nil
		return b, true
	}
	for id, b := range a.keys.panes {
		if b, ok := lift(b); ok {
			a.keys.panes[id] = b
			delete(a.keys.cache, b.account.ID)
		}
	}
	for _, bs := range a.keys.providers {
		for p, b := range bs {
			if b, ok := lift(b); ok {
				bs[p] = b
				delete(a.keys.cache, b.account.ID)
			}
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
	a.keys.mu.Lock()
	delete(a.keys.tunnels, paneID)
	delete(a.keys.carried, paneID)
	a.keys.mu.Unlock()
}

func (a *App) setShellTunnel(paneID core.ID, r tunnelRule) {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	if a.keys.tunnels == nil {
		a.keys.tunnels = map[core.ID]tunnelRule{}
	}
	a.keys.tunnels[paneID] = r
}

func (a *App) keyFor(ctx context.Context, paneID core.ID) (string, error) {
	a.keys.mu.Lock()
	b, ok := a.keys.panes[paneID]
	a.keys.mu.Unlock()
	if !ok {
		return "", agent.NotRegistered("this tab has no account from bento: restart it")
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
		a.keys.cache[acc.ID] = keyEntry{value: c.value, until: a.keyUntil(acc, now)}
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
	if b.refused != nil {
		return secrets.Value{}, b.refused
	}
	src := a.keySources()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	var raw string
	var err error
	if acc.Way != core.WayTerminal && acc.SignsInItself() {
		return secrets.Value{}, analytics.WrapFailure(signInMissing("a Claude plan signs in with claude: bento holds no token of it"), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.BentoSignInMissing++ })
	}
	switch acc.Way {
	case core.WayTerminal:
		return a.terminalKey(ctx, acc.Agent)
	case core.WayBrowser, core.WayPaste:
		raw, err = a.accountTokens().Get(acc.ID)
		if err != nil {
			err = analytics.WrapFailure(err, func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.SignInUnreadable++ })
		}
		if err == nil && strings.TrimSpace(raw) == "" {
			err = analytics.WrapFailure(signInMissing("bento holds no sign-in for it"), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.BentoSignInMissing++ })
		}
	case core.WayEnv:
		raw, err = src.Env(ctx, acc.Value)
		if err == nil && strings.TrimSpace(raw) == "" {
			err = analytics.WrapFailure(fmt.Errorf("$%s is empty in your login shell (a variable without export isn't read, nor one only ~/.zshrc sets: export it in ~/.zprofile)", acc.Value), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.VariableEmpty++ })
		}
	case core.WayFile:
		var keep []string
		home, _ := a.Files.UserHomeDir()
		if acc.Project() {
			keep = append([]string{b.dir}, a.agentWrites(acc.SpaceID, b.dir, b.agents.Sandbox)...)
			if in := secrets.Inside(keep, home, acc.Value, a.Files.EvalSymlinks); in != "" {
				return secrets.Value{}, secrets.Written(home, b.agents.Space, acc.Value, in, a.Files.EvalSymlinks)
			}
		}
		raw, err = src.File(acc.Value, keep)
		if in := (*files.InsideError)(nil); errors.As(err, &in) {
			return secrets.Value{}, secrets.Written(home, b.agents.Space, acc.Value, in.Folder, a.Files.EvalSymlinks)
		}
	case core.WayScript:
		if len(acc.Sources) > 0 {
			return a.legacyKey(ctx, b)
		}
		if acc.Project() && !b.allowed {
			return secrets.Value{}, errNoScript
		}
		raw, err = src.Command(ctx, b.dir, acc.Value)
		if err != nil {
			err = keyScriptError(acc, err)
		}
		if err == nil && strings.TrimSpace(raw) == "" {
			err = analytics.NewFailure("the script printed nothing", func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.ScriptPrintedNothing++ })
		}
	default:
		err = fmt.Errorf("unknown way to a key %q", acc.Way)
	}
	if err != nil {
		var script *keyScriptFailed
		if errors.As(err, &script) {
			return secrets.Value{}, keepFault(script, err)
		}
		text := said.Of(err)
		var exit interface{ ExitCode() int }
		if acc.Way == core.WayEnv && (errOutput(err) != "" || errors.As(err, &exit)) {
			text = sandboxSaid("bento couldn't read $"+acc.Value+" from your login shell.", "It", errOutput(err), err)
		}
		short := error(errors.New(text))
		if out := errOutput(err); out != "" {
			short = outputErr{text: text, out: out}
		}
		return secrets.Value{}, keepFault(short, err)
	}
	return secrets.NewValue(strings.TrimSpace(raw)), nil
}

type keyScriptFailed struct {
	account     string
	ended, said string
	code        int
	output      string
}

func (e *keyScriptFailed) KeptOutput() string { return e.output }

func (e *keyScriptFailed) Error() string {
	head := "The key script failed"
	if e.account != "" {
		head = e.account + "'s key script failed"
	}
	if e.said == "" {
		return head + ". " + upperFirst(e.ended) + " and said nothing."
	}
	if e.code > 0 {
		head += fmt.Sprintf(" (exit %d)", e.code)
	}
	return head + ". It said: " + e.said
}

func keyScriptError(acc core.Account, err error) error {
	f := &keyScriptFailed{account: acc.Name, ended: said.Of(err), code: -1}
	var cf *commandFailed
	if errors.As(err, &cf) {
		f.said = said.Why(cf.stderr)
		f.ended = said.Of(cf.err)
		f.output = core.KeepOutput(cf.stderr)
	} else {
		f.said = said.Why(err.Error())
	}
	var exit interface{ ExitCode() int }
	if errors.As(err, &exit) {
		f.code = exit.ExitCode()
	}
	return f
}

func (a *App) legacyKey(ctx context.Context, b keyBinding) (secrets.Value, error) {
	sec := core.Secret{Name: b.account.KeyVariable(), Sources: b.account.Sources}
	approved := func(string) bool { return b.allowed }
	src := &keptSources{Sources: a.keySources()}
	home, _ := a.Files.UserHomeDir()
	r := &secrets.Resolver{Sources: src, Home: home, Writes: a.agentWrites, Real: a.Files.EvalSymlinks}
	v, st := r.Resolve(ctx, b.account.SpaceID, b.dir, sec, secrets.May{Run: approved, Read: func(core.Secret) error { return b.refused }, Agents: b.agents}, true)
	if v.Empty() {
		return v, outputErr{text: cmp.Or(said.Why(st.Err), "its key didn't come"), out: core.KeepOutput(src.output())}
	}
	return v, nil
}

type keptSources struct {
	secrets.Sources
	mu   sync.Mutex
	outs []string
}

func (k *keptSources) Command(ctx context.Context, dir, command string) (string, error) {
	v, err := k.Sources.Command(ctx, dir, command)
	k.keep(err)
	return v, err
}

func (k *keptSources) Env(ctx context.Context, name string) (string, error) {
	v, err := k.Sources.Env(ctx, name)
	k.keep(err)
	return v, err
}

func (k *keptSources) keep(err error) {
	if out := errOutput(err); strings.TrimSpace(out) != "" {
		k.mu.Lock()
		k.outs = append(k.outs, out)
		k.mu.Unlock()
	}
}

func (k *keptSources) output() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return strings.Join(k.outs, "\n")
}

func (a *App) terminalKey(ctx context.Context, kind core.AgentKind) (secrets.Value, error) {
	si, err := a.terminalSignIn(ctx, kind)
	return si.AccessToken, err
}

func (a *App) terminalSignIn(_ context.Context, kind core.AgentKind) (TerminalSignIn, error) {
	si, err := a.keySources().Terminal(kind)
	if err != nil {
		if _, named := analytics.FailureOf(err); !named {
			err = analytics.WrapFailure(err, func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.SignInUnreadable++ })
		}
		return TerminalSignIn{}, keepFault(signInMissing(errLine(err)), err)
	}
	if si.AccessToken.Empty() {
		return TerminalSignIn{}, analytics.WrapFailure(signInMissing(kind.Display()+oswords.Say(" isn't signed in on this Mac")), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.SignInMissing++ })
	}
	if !si.ExpiresAt.IsZero() && !a.clock().Before(si.ExpiresAt) {
		return TerminalSignIn{}, analytics.WrapFailure(signInMissing("the sign-in of "+kind.Display()+oswords.Say(" on this Mac ran out")), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.SignInExpired++ })
	}
	a.sawTerminalSignIn(kind, si)
	return si, nil
}

func (a *App) sawTerminalSignIn(kind core.AgentKind, si TerminalSignIn) {
	sum := sha256.Sum256([]byte(si.AccessToken.Reveal()))
	a.keys.mu.Lock()
	changed := a.keys.terminalSeen[kind] != sum
	if changed {
		if a.keys.terminalSeen == nil {
			a.keys.terminalSeen = map[core.AgentKind][32]byte{}
		}
		a.keys.terminalSeen[kind] = sum
		a.keys.terminalGen++
	}
	a.keys.mu.Unlock()
	if changed {
		a.postIfRoom(a.tickHelperKeys)
	}
}

func (a *App) terminalSignInGen() int {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	return a.keys.terminalGen
}

func (a *App) handOverKey(paneID core.ID, kind core.AgentKind, sp core.Space, onMac, resume bool) (agent.AccountKey, core.Account) {
	if kind.Name() == core.AgentOpencode.Name() {
		return a.opencodeKeys(paneID, sp)
	}
	acc, ok := a.startsOn(paneID, kind, resume)
	if ok {
		a.apply(a.clock(), core.SetPaneAccountRan{PaneID: paneID, ID: acc.ID, Resume: resume})
	}
	return a.bindAccount(paneID, kind, sp, acc, ok, onMac), acc
}

func (a *App) startsOn(paneID core.ID, kind core.AgentKind, resume bool) (core.Account, bool) {
	return a.State.StartsOn(paneID, kind, resume)
}

func (a *App) bindAccount(paneID core.ID, kind core.AgentKind, sp core.Space, acc core.Account, ok, onMac bool) agent.AccountKey {
	a.unbindProviders(paneID)
	if !ok {
		a.unbindKey(paneID)
		return agent.AccountKey{}
	}
	if kind.Name() == string(core.AgentCodex) {
		return a.codexKey(paneID, acc, sp)
	}
	place := a.paneRunsIn(paneID)
	k, bind, proxied := a.claudeKeyFor(acc, kind, onMac, place)
	if !bind {
		a.unbindKey(paneID)
		return k
	}
	a.bindKey(paneID, keyBinding{account: acc, dir: expandPath(a.Files, sp.Path), agents: spaceAgents(sp), allowed: a.keyScriptAllowed(paneID, sp, acc), refused: a.accountRefused(acc), proxy: proxied,
		passive: proxied && bindsPassively(acc, kind, place)})
	return k
}

func (a *App) paneRunsIn(paneID core.ID) core.Place {
	if pl, ok := a.State.PlaceOfPane(paneID); ok {
		return pl
	}
	return a.State.PlaceIn("")
}

func bindsPassively(acc core.Account, kind core.AgentKind, place core.Place) bool {
	return kind.Name() == string(core.AgentClaude) && acc.SignsInItself() && place.PlansSignInHere()
}

func (a *App) bindAccountRan(paneID core.ID, kind core.AgentKind, sp core.Space, onMac bool) {
	_, _, p, found := a.State.Pane(paneID)
	if !found {
		return
	}
	if kind.Name() == core.AgentOpencode.Name() {
		a.bindOpencode(paneID, sp, p.AccountRan)
		return
	}
	acc, ok := a.State.Account(p.AccountRan)
	ok = ok && acc.Agent.Name() == kind.Name()
	a.bindAccount(paneID, kind, sp, acc, ok, onMac)
}

func (a *App) claudeKeyFor(acc core.Account, kind core.AgentKind, onMac bool, place core.Place) (k agent.AccountKey, bind, proxied bool) {
	claude := kind.Name() == string(core.AgentClaude)
	if claude && acc.SignsInItself() {
		return a.ownSignInKey(acc), true, true
	}
	proxied = claude
	k = agent.AccountKey{KeepMinutes: acc.KeepMinutes(), Env: accountEnv(acc)}
	switch {
	case proxied:
		k.Proxy = true
		k.Gateway = acc.Kind == core.AccountGateway
		if k.Gateway {
			g := acc.Gateway
			k.Models = &g
		}
		k.Env = core.StartEnv(nil, acc.Gets, a.proxyEnv(acc))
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

func (a *App) ownSignInKey(acc core.Account) agent.AccountKey {
	return agent.AccountKey{
		Proxy: true, SignsInItself: true, KeepMinutes: -1, CAPath: a.agentCA().CertPath(),
		Env:   core.StartEnv(nil, acc.Gets, []string{"CLAUDE_ENABLE_STREAM_WATCHDOG=0"}),
		Clear: []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_BASE_URL"},
	}
}

func accountEnv(acc core.Account) []string {
	var own []string
	if acc.Kind == core.AccountGateway && acc.Agent.Name() == string(core.AgentClaude) {
		own = append(own, "ANTHROPIC_BASE_URL="+acc.Gateway.URL)
		for _, m := range [][2]string{{"ANTHROPIC_DEFAULT_OPUS_MODEL", acc.Gateway.Opus}, {"ANTHROPIC_DEFAULT_SONNET_MODEL", acc.Gateway.Sonnet}, {"ANTHROPIC_DEFAULT_HAIKU_MODEL", acc.Gateway.Haiku}} {
			if m[1] != "" {
				own = append(own, m[0]+"="+m[1])
			}
		}
	}
	return core.StartEnv(nil, acc.Gets, own)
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
}

func (m macKeySources) Terminal(kind core.AgentKind) (TerminalSignIn, error) {
	return TerminalSignIn{}, fmt.Errorf("bento reads no sign-in of %s here", kind.Display())
}
