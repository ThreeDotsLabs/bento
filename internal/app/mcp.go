package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/httppool"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type MCPConfig struct {
	Store         mcp.Store
	LogDir        string
	HTTP          *http.Client
	GitHubURL     string
	ProgressEvery time.Duration
	SignIn        func(ctx context.Context, url string) (mcp.Token, error)
	SignInWait    time.Duration
	Browser       func() string
	LearnTools    bool
	ToolsFile     string
}

type mcpRuntime struct {
	once     sync.Once
	made     atomic.Bool
	proxy    *mcp.Proxy
	auth     *mcp.AgentAuth
	creds    *mcp.Credentials
	tools    *mcp.Tools
	log      *mcp.Log
	oauth    *mcp.OAuth
	confined confinedClients

	mu          sync.Mutex
	panes       map[core.ID]*paneMCP
	setups      map[core.ID]mcpStart
	keyCommands map[string]string
	shellVars   map[string]string
	book        core.PermBook
	offs        map[string]string
	private     map[string]bool
	owners      map[string]int
	ownersRead  bool
	learned     map[string]bool
	saving      sync.Mutex

	answers map[core.ID]json.RawMessage
	signIns map[string][]signInWaiter
	reads   map[core.ID][]chan askAnswer
	signing map[string]*mcpSignInRun
	typed   map[string]mcp.App
	forbade map[string]time.Time
	asks    map[core.ID]chan core.MCPAskAnswered
}

type signInWaiter struct {
	caller core.ID
	ch     chan askAnswer
}

type askAnswer struct {
	err  error
	late *lateAnswer
}

type lateAnswer struct {
	caller core.ID
	text   string
	pass   *core.GitHubPass
	calls  int
}

func (l *lateAnswer) tell(a *App) {
	if l == nil || l.text == "" && l.pass == nil {
		return
	}
	now := a.now()
	a.apply(now, core.TellLateAnswer{Caller: l.caller, Text: l.text, Pass: l.pass, At: now})
}

func (l *lateAnswer) lost(a *App) {
	if l == nil {
		return
	}
	if l.calls--; l.calls == 0 {
		l.tell(a)
	}
}

type paneMCP struct {
	space, worktree core.ID
	main            string
	secrets         []core.Secret
	gate            *secretGate
	settings        core.MCPSettings
	targets         map[string]mcp.Target
	urls            map[string]string
	asked           map[string]string
	yours           map[string]bool
}

func (a *App) mcpRT() *mcpRuntime {
	r := &a.mcpx
	r.once.Do(func() {
		var store mcp.Store = mcp.NewCachedStore(storedMCP{store: a.secrets()})
		if a.MCPServers.Store != nil {
			store = a.MCPServers.Store
		}
		store = githubStore{Store: store, url: a.githubMCPURL, token: a.currentToken}
		client := a.MCPServers.HTTP
		if client == nil {
			client = &http.Client{Transport: httppool.PassThrough()}
		}
		r.tools = &mcp.Tools{}
		a.loadMCPTools(r)
		r.oauth = &mcp.OAuth{HTTP: client}
		r.creds = &mcp.Credentials{Store: store, Expand: a.mcpExpand, Command: a.mcpKeyCommand, OAuth: r.oauth}
		r.log = &mcp.Log{Files: a.Files, Dir: a.MCPServers.LogDir}
		r.proxy = &mcp.Proxy{Creds: r.creds, Holder: mcpHolder{a}, Tools: r.tools, HTTP: client, ClientFor: a.mcpClientFor, Every: a.MCPServers.ProgressEvery, Log: func(t mcp.Target, e mcp.Entry) {
			_ = r.log.Append(t.Worktree, e)
		}}
		r.creds.OnRefused = func(url string, k mcp.KeyRefused) { a.post(func() { a.keyRefused(url, k) }) }
		r.proxy.Visible = func(ctx context.Context, repo string) (bool, bool) { return a.repoPrivate(ctx, repo) }
		r.proxy.Found = func(t mcp.Target, tool string, _ json.RawMessage, f mcp.Found) {
			if len(f.Private) > 0 {
				a.post(func() { a.searchFound(core.ID(t.Caller), tool, f, a.now()) })
			}
		}
		r.proxy.Forbidden = func(t mcp.Target, why mcp.Refusal) { a.post(func() { a.serverForbade(t, why) }) }
		r.proxy.Unreachable = func(url string, _ error) {
			now := a.now()
			reach := mcp.CheckReach(context.Background(), url, now)
			a.post(func() { a.noteReach(url, reach) })
		}
		r.made.Store(true)
	})
	return r
}

func (a *App) keyRefused(url string, k mcp.KeyRefused) {
	a.forgetMCPCredential(url)
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: k.Error(), Body: k.Server + "'s calls fail until its key is changed: Change Key… in Settings › MCP Sign-ins, or on its space's MCP and permissions."}})
}

func (a *App) noteReach(url string, r mcp.Reach) {
	v := &a.mcpv
	if v.reach == nil {
		v.reach = map[string]mcp.Reach{}
	}
	v.reach[url] = r
}

func (a *App) MCPKeyRefused(url string) (mcp.KeyRefused, bool) { return a.mcpRT().creds.Refusal(url) }

func (a *App) githubMCPURL() string {
	if a.MCPServers.GitHubURL != "" {
		return a.MCPServers.GitHubURL
	}
	return mcp.GitHubURL
}

func (a *App) githubServer() mcp.Server {
	s := mcp.GitHubServer()
	s.URL = a.githubMCPURL()
	return s
}

func (a *App) setupMCP() {
	if a.hooks == nil {
		return
	}
	a.hooks.SetProxy(a.serveMCPProxy)
	a.hooks.SetProxyAuth(a.serveMCPProxyAuth)
	a.hooks.SetAsk(a.askHook)
	a.hooks.SetTurnNotes(a.takeTurnNotes)
	a.hooks.SetRewake(a.takeRewake)
	for _, ag := range a.State.Agents {
		a.syncTurnNotes(ag.ID)
		a.syncRewake(ag.ID)
	}
	a.hooks.SetMCPConfig(a.serveCodexMCPSetup)
	a.hooks.SetMCPSandbox(a.serveSandboxServers)
}

func (r *mcpRuntime) pane(id core.ID) (*paneMCP, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.panes[id]
	return p, ok
}

func (a *App) registerMCP(pane core.ID, p *paneMCP) {
	r := &a.mcpx
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.panes == nil {
		r.panes = map[core.ID]*paneMCP{}
	}
	r.panes[pane] = p
	if r.keyCommands == nil {
		r.keyCommands = map[string]string{}
	}
}

func (a *App) forgetMCP(pane core.ID) {
	r := &a.mcpx
	r.mu.Lock()
	if p := r.panes[pane]; p != nil {
		for _, t := range p.targets {
			delete(r.offs, t.Key())
		}
	}
	delete(r.panes, pane)
	delete(r.setups, pane)
	r.mu.Unlock()
}

func (a *App) serveMCPProxy(pane core.ID, server string, w http.ResponseWriter, req *http.Request) {
	p, ok := a.mcpx.pane(pane)
	var t mcp.Target
	if ok {
		t, ok = p.targets[server]
	}
	if !ok {
		agent.MarkRefused(w, agent.RefusedNotRegistered)
		http.Error(w, "bento proxies no server "+server+" for this agent", http.StatusNotFound)
		return
	}
	a.mcpRT().proxy.Serve(w, req, t)
}

func (a *App) serveMCPProxyAuth(pane core.ID, server string, at agent.ProxyAuthAt, w http.ResponseWriter, req *http.Request) {
	p, ok := a.mcpx.pane(pane)
	var t mcp.Target
	if ok {
		t, ok = p.targets[server]
	}
	if !ok {
		http.Error(w, "bento proxies no server "+server+" for this agent", http.StatusNotFound)
		return
	}
	r := a.mcpRT()
	r.mu.Lock()
	if r.auth == nil {
		r.auth = &mcp.AgentAuth{Proxy: r.proxy, Now: a.now, Deliver: a.deliverAgentSignIn}
	}
	auth := r.auth
	r.mu.Unlock()
	auth.Serve(w, req, t, mcp.Where{Resource: at.Resource, Browser: a.hooks.Base() + at.Path}, at.Sub)
}

func (a *App) deliverAgentSignIn(ctx context.Context, t mcp.Target, back *url.URL) (bool, error) {
	port, err := strconv.Atoi(back.Port())
	if err != nil || port <= 0 {
		return false, nil
	}
	var sb forwardSandbox
	var ok bool
	if err := a.onLoop(ctx, func() { sb, ok = a.forwardSandboxOf(core.ID(t.Caller)) }); err != nil {
		return true, err
	}
	if !ok {
		return false, nil
	}
	dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	conn, err := sb.dial(dctx, port)
	if err != nil {
		return true, fmt.Errorf("bento couldn't reach the agent's sign-in on port %d inside its sandbox: %w.", port, err)
	}
	if err := mcp.DeliverOver(conn, back); err != nil {
		return true, fmt.Errorf("%w.", err)
	}
	return true, nil
}

func (a *App) mcpExpand(ctx context.Context, t mcp.Target, name string) (string, error) {
	r := a.mcpRT()
	if p, ok := r.pane(core.ID(t.Caller)); ok {
		for _, sec := range p.secrets {
			if sec.Name != name {
				continue
			}
			v, st := a.resolver().Resolve(ctx, p.space, p.main, sec, p.gate.may(), false)
			if v.Empty() {
				return "", fmt.Errorf("The secret %s couldn't be read. %s", name, st.Err)
			}
			return v.Reveal(), nil
		}
	}
	r.mu.Lock()
	v, ok := r.shellVars[name]
	r.mu.Unlock()
	if ok {
		return v, nil
	}
	v, err := a.macCommands().Env(ctx, name)
	if err != nil {
		return "", err
	}
	r.mu.Lock()
	if r.shellVars == nil {
		r.shellVars = map[string]string{}
	}
	r.shellVars[name] = v
	r.mu.Unlock()
	return v, nil
}

func (a *App) mcpKeyCommand(ctx context.Context, url string) (string, error) {
	r := a.mcpRT()
	r.mu.Lock()
	cmd := r.keyCommands[url]
	r.mu.Unlock()
	if cmd == "" {
		return "", nil
	}
	return a.macCommands().Command(ctx, a.Files.TempDir(), cmd)
}

func (a *App) syncMCPSettings() {
	r := &a.mcpx
	r.mu.Lock()
	r.keyCommands = map[string]string{}
	for k, v := range a.State.Settings.MCP.KeyCommands {
		r.keyCommands[k] = v
	}
	r.mu.Unlock()
	a.syncMCPRules()
}

func (a *App) syncMCPRules() {
	book := a.State.PermBook()
	r := &a.mcpx
	r.mu.Lock()
	r.book = book
	targets := []mcp.Target{}
	for _, p := range r.panes {
		for _, t := range p.targets {
			targets = append(targets, t)
		}
	}
	r.mu.Unlock()
	if !r.made.Load() {
		return
	}
	var changed []string
	for _, t := range targets {
		if a.noteOffs(t) {
			changed = append(changed, t.Key())
		}
	}
	if len(changed) > 0 {
		proxy := r.proxy
		a.background(func() { proxy.ListChanged(changed...) })
	}
}

func (a *App) noteOffs(t mcp.Target) bool {
	r := a.mcpRT()
	var off []string
	for _, tool := range r.tools.Of(t.Server.URL) {
		if a.mcpDecide(t, tool).Off {
			off = append(off, tool.Name)
		}
	}
	now := strings.Join(off, "\x00")
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.offs == nil {
		r.offs = map[string]string{}
	}
	was, known := r.offs[t.Key()]
	r.offs[t.Key()] = now
	return known && was != now
}

func mcpMark(tool mcp.Tool, listed bool) core.MCPMark { return mcp.MarkOf(tool, listed) }

func (a *App) mcpPermission(t mcp.Target, tool mcp.Tool) (core.Permission, core.PermBook) {
	r := &a.mcpx
	listed := false
	if r.tools != nil {
		if known, ok := r.tools.Tool(t.Server.URL, tool.Name); ok {
			tool, listed = known, true
		}
	}
	r.mu.Lock()
	book := r.book
	r.mu.Unlock()
	call := core.PermissionCall{Caller: core.ID(t.Caller), SpaceID: core.ID(t.Space), Server: t.Server.Name, Tool: tool.Name,
		Mark: mcpMark(tool, listed), Yours: t.Server.Yours(), Tightened: tool.Tightened}
	return book.Resolve(call), book
}

func (a *App) permBook() core.PermBook {
	r := &a.mcpx
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.book
}

func (a *App) mcpDecide(t mcp.Target, tool mcp.Tool) mcp.Decision {
	p, book := a.mcpPermission(t, tool)
	d := mcp.Decision{Off: p.Off(), Runs: p.Runs(), Why: p.Why}
	if d.Off {
		space := book.SpaceName(core.ID(t.Space))
		d.Refusal = core.OffWords(p, tool.Name, space)
		if book.ServerOff(core.ID(t.Space), t.Server.Name, t.Server.Yours()) {
			d.Refusal = core.ServerOffWords(t.Server.Name, space) + "; " + tool.Name + " did not run."
		}
	}
	return d
}

type mcpStart struct {
	effective                     []mcp.Server
	initialPlanDone               chan struct{}
	pane, space, worktree         core.ID
	kind                          core.AgentKind
	dir, root                     string
	wtPath                        string
	ahead                         *launchAhead
	config                        string
	sandboxed, ownConfig, managed bool
	macLocalhost                  bool
	settings                      core.MCPSettings
	consents                      []core.MCPConsent
	github                        bool
	base                          string
	running                       bool
	route                         codexRoute
	main                          string
	secrets                       []core.Secret
	gate                          *secretGate
}

type mcpStarted struct {
	uses    []mcp.Use
	swapped map[string]bool
	servers map[string]any
	ask     []string
	asked   map[string]string
	deny    []string
	repo    mcp.Answers
}

func (a *App) mcpStartFor(pane core.ID, sp core.Space, wt core.Worktree, kind core.AgentKind, dir string, sandboxed, ownConfig bool, route codexRoute) mcpStart {
	config := a.ClaudeConfig
	switch kind {
	case core.AgentCodex:
		config = ""
		if a.Accounts.CodexHome != "" {
			config = filepath.Join(a.Accounts.CodexHome, "config.toml")
		}
	case core.AgentOpencode:
		config = agent.OpencodeConfigFile(a.Files)
	}
	return mcpStart{
		pane: pane, space: sp.ID, worktree: wt.ID, kind: kind, dir: dir, wtPath: expandHome(a.Files, wt.Path), route: route,
		config: config, sandboxed: sandboxed, ownConfig: ownConfig, managed: kind == core.AgentClaude && a.managedMCPOn(),
		settings: sp.MCP.OnMac(a.State.Settings.MCP), consents: slices.Clone(a.State.MCP.Consents),
		github: a.currentToken() != "" && a.State.Settings.Concierge.Agents != core.AgentsNone,
		main:   expandPath(a.Files, sp.Path), secrets: slices.Clone(sp.Sandbox.Secrets),
		gate: newSecretGate(sp, a.State.Sandboxing),
	}
}

func (a *App) projectMCPFiles(st mcpStart) []mcp.File {
	if own, ok := a.ownProjectMCPFiles(st); ok {
		return own
	}
	return readMCPJSON(a.Files, st.dir, "", "").mcp
}

func (a *App) ownProjectMCPFiles(st mcpStart) ([]mcp.File, bool) {
	if st.ahead != nil && st.ahead.dir == st.dir {
		return st.ahead.own, st.ahead.ownOK
	}
	return agent.OwnProjectMCPFiles(st.kind, a.Files, st.dir)
}

func (st mcpStart) rootOn(fsys files.FS) string {
	if st.root != "" {
		return st.root
	}
	if st.ahead != nil {
		return st.ahead.root
	}
	return dirOrHome(fsys, st.wtPath)
}

func (a *App) claudeFiles(st mcpStart) claudeFiles {
	root := st.rootOn(a.Files)
	if st.ahead != nil && st.ahead.dir == st.dir && st.ahead.root == root {
		return st.ahead.repo
	}
	return readMCPJSON(a.Files, st.dir, root, a.UserSettings)
}

func (a *App) planUses(st mcpStart) []mcp.Use {
	kind := agent.MCPKindOf(st.kind)
	config := a.startConfig(st)
	servers := slices.Clone(st.effective)
	if st.effective == nil {
		servers = kind.Servers(a.projectMCPFiles(st), config, st.dir)
	}
	if st.github {
		servers = append(servers, a.githubServer())
	}
	book := a.permBook()
	uses := mcp.Plan(servers, mcp.Facts{
		Sandboxed: st.sandboxed, OwnConfig: st.ownConfig, Managed: st.managed, MacLocalhost: st.macLocalhost, Settings: st.settings,
		Consented: func(s mcp.Server) bool {
			_, use := core.ConsentOf(st.consents, st.space, st.worktree, s.Name, s.Hash())
			return use
		},
		Holds:  func(s mcp.Server) bool { return !book.AllRun(st.space, s.Name, s.Yours()) },
		Off:    func(s mcp.Server) bool { return book.ServerOff(st.space, s.Name, s.Yours()) },
		Secret: st.secretFor(),
	})
	if !kind.Asks() {
		for i := range uses {
			if uses[i].Hold == mcp.HeldByAsk {
				uses[i].Hold, uses[i].Why = mcp.HeldByNone, strings.Join(kind.Limits(), "; ")
			}
		}
	}
	return uses
}

func askedWhy(asked map[string]string) map[string]string {
	out := make(map[string]string, len(asked))
	for name, why := range asked {
		out["mcp__"+name] = why
	}
	return out
}

func (a *App) connectorsFor(st mcpStart) []string {
	if !st.sandboxed || st.kind == core.AgentCodex || st.config == "" {
		return nil
	}
	b, err := a.Files.ReadFile(st.config)
	if err != nil {
		return nil
	}
	return mcp.Connectors(b)
}

func (a *App) planMCP(st mcpStart) mcpStarted {
	if st.initialPlanDone != nil {
		defer close(st.initialPlanDone)
	}
	if st.initialPlanDone == nil && !st.running && st.route == codexAsks && st.pane != "" && st.base != "" {
		a.mcpx.mu.Lock()
		if a.mcpx.setups == nil {
			a.mcpx.setups = map[core.ID]mcpStart{}
		}
		a.mcpx.setups[st.pane] = st
		a.mcpx.mu.Unlock()
	}
	if st.base == "" {
		st.sandboxed, st.github = false, false
	}
	uses := a.planUses(st)
	out, p := a.mcpPlanned(st, uses)
	a.registerMCP(st.pane, p)
	for _, t := range p.targets {
		a.noteOffs(t)
	}
	if a.MCPServers.LearnTools && st.base != "" {
		a.learnAskedTools(st, uses)
	}
	shown := make([]core.MCPServerUse, 0, len(uses))
	for _, u := range uses {
		shown = append(shown, useShown(u))
	}
	a.post(func() {
		if _, _, _, ok := a.State.Pane(st.pane); ok {
			a.apply(a.now(), core.SetPaneMCP{PaneID: st.pane, Uses: shown, Kept: st.running})
		}
	})
	return out
}

func (a *App) mcpPlanned(st mcpStart, uses []mcp.Use) (mcpStarted, *paneMCP) {
	kind := agent.MCPKindOf(st.kind)
	out := mcpStarted{uses: uses, swapped: mcp.Swapped(uses)}
	out.repo = mcp.RepoAnswers(uses, st.decided)
	if st.kind == core.AgentClaude {
		a.repoPlugins(&out.repo, a.claudeFiles(st))
	}
	p := &paneMCP{space: st.space, worktree: st.worktree, main: st.main, secrets: st.secrets, gate: st.gate, settings: st.settings, targets: map[string]mcp.Target{}, urls: map[string]string{}, asked: map[string]string{}, yours: map[string]bool{}}
	if kind.Asks() && st.base != "" {
		book := a.permBook()
		connectors := a.connectorsFor(st)
		yours := map[string]bool{}
		for _, c := range connectors {
			yours[c] = true
		}
		for _, u := range uses {
			yours[mcp.ClaudeName(u.Name)] = u.Yours()
		}
		out.ask = mcp.AskRules(uses, connectors, func(name string) bool { return !book.AllRun(st.space, name, yours[name]) })
		out.deny = mcp.DenyRules(uses, connectors,
			func(name string) bool {
				return book.ServerOff(st.space, mcp.ClaudeName(name), yours[mcp.ClaudeName(name)])
			},
			func(name string) []string {
				return book.OffTools(st.space, mcp.ClaudeName(name), yours[mcp.ClaudeName(name)])
			})
		maps.Copy(p.yours, yours)
		for _, c := range connectors {
			p.asked[c] = "a connector: bento can't hold it"
		}
		for _, u := range uses {
			if u.Hold == mcp.HeldByAsk {
				p.asked[mcp.ClaudeName(u.Name)] = cmp.Or(u.Why, "beside the agent: bento can't hold it")
			}
		}
		for name := range p.asked {
			if !slices.Contains(out.ask, "mcp__"+name) {
				delete(p.asked, name)
			}
		}
		out.asked = askedWhy(p.asked)
	}
	proxied := map[string]string{}
	for _, u := range uses {
		if u.Remote() {
			p.urls[mcp.ClaudeName(u.Name)] = u.URL
		}
		if u.Route != mcp.ThroughBento || st.base == "" {
			continue
		}
		p.targets[u.Name] = mcp.Target{Caller: string(st.pane), Worktree: string(st.worktree), Space: string(st.space), Server: u.Server, Hold: u.Hold == mcp.HeldByProxy, GitHub: u.Source == mcp.FromBento}
		proxied[u.Name] = st.base + agent.MCPProxyPath + u.Name
	}
	out.servers = kind.Config(proxied)
	for name, e := range agent.DirectConfig(st.kind, mcp.Direct(uses)) {
		if _, taken := out.servers[name]; !taken {
			if out.servers == nil {
				out.servers = map[string]any{}
			}
			out.servers[name] = e
		}
	}
	return out, p
}

func useShown(u mcp.Use) core.MCPServerUse {
	return core.MCPServerUse{Name: u.Name, Hash: u.Hash(), Host: u.Host(), Source: string(u.Source), Route: string(u.Route), Hold: string(u.Hold), Why: u.Why,
		URL: u.URL, Command: u.CommandLine(), Sends: u.Sends(), File: u.File}
}

func (a *App) startMCP(l *agent.Launch, pane core.ID, sp core.Space, wt core.Worktree, kind core.AgentKind, dir string, route codexRoute, ahead *launchAhead) {
	st := a.mcpStartFor(pane, sp, wt, kind, dir, false, true, route)
	st.ahead = ahead
	if kind == core.AgentCodex {
		source := a.Accounts.CodexHome
		for _, kv := range l.Key.Env {
			if home, ok := strings.CutPrefix(kv, "CODEX_HOME="); ok {
				source = home
			}
		}
		if l.SourceConfigHome == "" {
			l.SourceConfigHome = source
		}
		if l.SourceConfigHome != "" {
			l.SourceConfigHome = agent.CodexConfigHome(*l)
			st.config = filepath.Join(l.SourceConfigHome, "config.toml")
		}
	}
	st.base = l.HookURL
	a.offWithoutSandbox(l, sp, kind, st.config)
	a.registerOwnMCP(&st, l.ManagedMCP)
	if st.github {
		gh := a.githubServer()
		l.MCPConfig = withServers(l.MCPConfig, agent.MCPKindOf(kind).Config(map[string]string{gh.Name: l.HookURL + agent.MCPProxyPath + gh.Name}))
	}
	a.secretServersWithoutSandbox(l, &st)
	l.RepoMCP = a.repoAnswersWithoutSandbox(*l, st)
	if kind == core.AgentCodex && a.hooks != nil {
		a.hooks.SetMCPAliases(pane, agent.CodexMCPAliases(l.MCPConfig, l.ToolsURL))
		l.ConfigureCodexMCP = a.configureCodexMCP(st, l.ToolsURL)
		switch route {
		case codexInBento:
			return
		case codexAsks:
			st.initialPlanDone = make(chan struct{})
			a.mcpx.mu.Lock()
			if a.mcpx.setups == nil {
				a.mcpx.setups = map[core.ID]mcpStart{}
			}
			a.mcpx.setups[pane] = st
			a.mcpx.mu.Unlock()
		}
	}
	a.background(func() { a.planMCP(st) })
}

func (a *App) secretServersWithoutSandbox(l *agent.Launch, st *mcpStart) {
	proxied, targets := a.secretServers(*l, *st)
	if len(proxied) == 0 {
		return
	}
	l.MCPConfig = withServers(l.MCPConfig, agent.MCPKindOf(st.kind).Config(proxied))
	if st.github {
		gh := a.githubServer()
		targets[gh.Name] = mcp.Target{Caller: string(st.pane), Worktree: string(st.worktree), Space: string(st.space), Server: gh, GitHub: true}
	}
	a.registerMCP(st.pane, &paneMCP{space: st.space, worktree: st.worktree, main: st.main, secrets: st.secrets, gate: st.gate, settings: st.settings, targets: targets})
}

func (a *App) repoAnswersWithoutSandbox(l agent.Launch, st mcpStart) mcp.Answers {
	out := a.spaceRepoAnswers(st)
	_, targets := a.secretServers(l, st)
	for name, t := range targets {
		if t.Server.Source != mcp.FromProject {
			continue
		}
		delete(out.Servers, name)
		if !slices.Contains(out.Disabled, name) {
			out.Disabled = append(out.Disabled, name)
		}
	}
	slices.Sort(out.Disabled)
	return out
}

func (a *App) spaceRepoAnswers(st mcpStart) mcp.Answers {
	read := a.claudeFiles(st)
	project := read.mcp
	if own, ok := a.ownProjectMCPFiles(st); ok {
		project = own
	}
	servers := agent.MCPKindOf(st.kind).Servers(project, nil, st.dir)
	consented := func(s mcp.Server) bool { _, use := st.decided(s); return use }
	out := mcp.RepoAnswers(mcp.Plan(servers, mcp.Facts{OwnConfig: true, Settings: st.settings, Consented: consented}), st.decided)
	a.repoPlugins(&out, read)
	return out
}

func (a *App) secretServers(l agent.Launch, st mcpStart) (map[string]string, map[string]mcp.Target) {
	if l.ManagedMCP || st.base == "" {
		return nil, nil
	}
	kind := agent.MCPKindOf(st.kind)
	var servers []mcp.Server
	if len(st.secrets) > 0 {
		servers = kind.Servers(a.projectMCPFiles(st), nil, st.dir)
	}
	for _, s := range a.ownAppServers(st.kind, st.config, st.dir) {
		if !slices.ContainsFunc(servers, func(o mcp.Server) bool { return o.Name == s.Name }) {
			servers = append(servers, s)
		}
	}
	uses := mcp.Plan(servers, mcp.Facts{
		OwnConfig: true, Settings: st.settings, Secret: st.secretFor(),
		Consented: func(s mcp.Server) bool {
			_, use := core.ConsentOf(st.consents, st.space, st.worktree, s.Name, s.Hash())
			return use
		},
	})
	proxied := map[string]string{}
	targets := map[string]mcp.Target{}
	for _, u := range uses {
		if u.Route != mcp.ThroughBento || u.Source == mcp.FromBento {
			continue
		}
		proxied[u.Name] = st.base + agent.MCPProxyPath + u.Name
		targets[u.Name] = mcp.Target{Caller: string(st.pane), Worktree: string(st.worktree), Space: string(st.space), Server: u.Server}
	}
	return proxied, targets
}

func (a *App) startConfig(st mcpStart) []byte {
	if st.config == "" {
		return nil
	}
	if st.kind == core.AgentOpencode {
		b, _, _ := agent.ReadOpencodeConfig(a.Files, st.config)
		return b
	}
	b, _ := a.Files.ReadFile(st.config)
	return b
}

func (st mcpStart) secretFor() func(string) bool {
	if st.kind != core.AgentClaude {
		return nil
	}
	return st.hasSecret
}

func (st mcpStart) decided(s mcp.Server) (bool, bool) {
	return core.ConsentOf(st.consents, st.space, st.worktree, s.Name, s.Hash())
}

func (st mcpStart) hasSecret(name string) bool {
	return slices.ContainsFunc(st.secrets, func(s core.Secret) bool { return s.Name == name })
}

func (a *App) registerOwnMCP(st *mcpStart, managed bool) {
	if st.github && (!managed || st.kind != core.AgentClaude) && st.base != "" {
		gh := a.githubServer()
		a.registerMCP(st.pane, &paneMCP{space: st.space, worktree: st.worktree, main: st.main, secrets: st.secrets, gate: st.gate, settings: st.settings, targets: map[string]mcp.Target{
			gh.Name: {Caller: string(st.pane), Worktree: string(st.worktree), Space: string(st.space), Server: gh, GitHub: true},
		}})
		return
	}
	st.github = false
	a.registerMCP(st.pane, &paneMCP{space: st.space, worktree: st.worktree, settings: st.settings, targets: map[string]mcp.Target{}})
}

func (a *App) offWithoutSandbox(l *agent.Launch, sp core.Space, kind core.AgentKind, config string) {
	book := a.State.PermBook()
	off := func(name string) bool { return book.ServerOff(sp.ID, name, true) }
	tools := func(name string) []string { return book.OffTools(sp.ID, name, true) }
	if kind == core.AgentCodex {
		if config == "" {
			return
		}
		b, err := a.Files.ReadFile(config)
		if err != nil {
			return
		}
		var names []string
		for _, s := range agent.MCPKindOf(kind).Servers(nil, b, "") {
			names = append(names, s.Name)
		}
		l.CodexMCP = agent.CodexMCPOff(names, off, tools)
		return
	}
	var deny []string
	for _, server := range book.RuledServers(sp.ID) {
		if off(server) {
			deny = append(deny, "mcp__"+mcp.ClaudeName(server))
			continue
		}
		for _, t := range tools(server) {
			deny = append(deny, "mcp__"+mcp.ClaudeName(server)+"__"+t)
		}
	}
	l.DenyMCP = deny
}

func (a *App) learnAskedTools(st mcpStart, uses []mcp.Use) {
	r := a.mcpRT()
	for _, u := range uses {
		if u.Hold != mcp.HeldByAsk || !u.Remote() {
			continue
		}
		if u.Source == mcp.FromProject {
			if _, use := core.ConsentOf(st.consents, st.space, st.worktree, u.Name, u.Hash()); !use {
				continue
			}
		}
		r.mu.Lock()
		done := r.learned[u.URL]
		if r.learned == nil {
			r.learned = map[string]bool{}
		}
		r.learned[u.URL] = true
		r.mu.Unlock()
		if done {
			continue
		}
		t := mcp.Target{Caller: string(st.pane), Worktree: string(st.worktree), Space: string(st.space), Server: u.Server}
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			_, _ = r.proxy.ListTools(ctx, t)
		})
	}
}

func (a *App) loadMCPTools(r *mcpRuntime) {
	path := a.MCPServers.ToolsFile
	if path == "" {
		return
	}
	if b, err := a.Files.ReadFile(path); err == nil {
		var saved mcp.SavedTools
		if json.Unmarshal(b, &saved) == nil {
			r.tools.Restore(saved)
		}
	}
	r.tools.OnChange = func() {
		a.background(func() { a.saveMCPTools(r, path) })
	}
}

func (a *App) saveMCPTools(r *mcpRuntime, path string) {
	r.saving.Lock()
	defer r.saving.Unlock()
	b, err := json.Marshal(r.tools.Save())
	if err != nil {
		return
	}
	if err := a.Files.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	_ = spacefile.WriteAtomic(a.Files, path, b)
}

type claudeFiles struct {
	mcp, settings []mcp.File
	user          []byte
}

func readMCPJSON(fsys files.FS, dir, root, userSettings string) claudeFiles {
	out := claudeFiles{mcp: agent.ReadMCPJSON(fsys, dir)}
	if root != "" {
		out.settings = agent.RepoSettingsFiles(fsys, dir, root)
	}
	if userSettings != "" {
		out.user, _ = files.ReadPlainFile(fsys, userSettings, 1<<20)
	}
	return out
}

func (a *App) repoPlugins(repo *mcp.Answers, f claudeFiles) {
	repo.Plugins, repo.NoRepoSettings = mcp.RepoPlugins(f.settings, f.user)
}

func withServers(base string, servers map[string]any) string {
	if len(servers) == 0 {
		return base
	}
	cfg := map[string]map[string]any{}
	if base != "" {
		_ = json.Unmarshal([]byte(base), &cfg)
	}
	if cfg["mcpServers"] == nil {
		cfg["mcpServers"] = map[string]any{}
	}
	for k, v := range servers {
		if _, taken := cfg["mcpServers"][k]; !taken {
			cfg["mcpServers"][k] = v
		}
	}
	b, _ := json.Marshal(cfg)
	return string(b)
}

func swappedKeys(keys, dir string, swapped map[string]bool) string {
	next, err := agent.MCPKindOf(core.AgentClaude).Swap([]byte(keys), dir, swapped)
	if err != nil {
		return keys
	}
	return string(next)
}

type mcpHolder struct{ a *App }

func (h mcpHolder) Hold(ctx context.Context, c mcp.Call, wait mcp.Waiting) mcp.Outcome {
	perm, _ := h.a.mcpPermission(c.Target, c.Tool)
	out := h.a.holdCall(ctx, heldCall{caller: core.ID(c.Target.Caller), server: c.Target.Server.Name, url: c.Target.Server.URL, tool: c.Tool, args: c.Args,
		yours: c.Target.Server.Yours(), why: perm.Why}, wait)
	o := mcp.Outcome{Text: out.text, Decision: out.decision, Card: string(out.card)}
	if out.run {
		o.Result = out.result
		if o.Result == nil {
			o.Text = "bento ran the call after the user approved it. The server answered: " + cmp.Or(out.answer, "(nothing bento kept)")
		}
	}
	return o
}

func (h mcpHolder) SignIn(ctx context.Context, t mcp.Target, tool string, wait mcp.Waiting) error {
	return h.a.waitForSignIn(ctx, core.ID(t.Caller), t.Server.Name, t.Server.URL, tool, wait)
}

func (h mcpHolder) Read(ctx context.Context, c mcp.Call, wait mcp.Waiting) error {
	return h.a.checkGitHubRead(ctx, core.ID(c.Target.Caller), c.Tool.Name, c.Args, searchReach(c), wait)
}

func (a *App) callerWord(caller core.ID) string {
	if caller == core.CallerConcierge {
		return "the Concierge"
	}
	if ag, ok := a.State.AgentForPane(caller); ok && ag.Name != "" {
		return ag.Name
	}
	return "the agent"
}

func (h mcpHolder) Decide(t mcp.Target, tool mcp.Tool) mcp.Decision {
	return h.a.mcpDecide(t, tool)
}

type heldCall struct {
	caller      core.ID
	server, url string
	tool        mcp.Tool
	args        json.RawMessage
	yours       bool
	why         string
}

type heldOutcome struct {
	card     core.ID
	run      bool
	result   json.RawMessage
	args     json.RawMessage
	answer   string
	text     string
	decision string
}

func (a *App) holdCall(ctx context.Context, c heldCall, wait mcp.Waiting) heldOutcome {
	var cardID core.ID
	var woken chan struct{}
	var done *heldOutcome
	var words string
	if err := a.onLoop(ctx, func() {
		if ctx.Err() != nil {
			done = &heldOutcome{text: ctx.Err().Error()}
			return
		}
		now := a.now()
		card, ok := a.heldCardOf(c)
		if !ok {
			row, err := mcpRow(c)
			if err != nil {
				done = &heldOutcome{text: err.Error(), decision: mcp.DecisionRejected}
				return
			}
			var wt core.ID
			if _, w, _, ok := a.State.Pane(c.caller); ok {
				wt = w.ID
			}
			a.apply(now, core.StageApproval{Caller: c.caller, CallerName: a.callerName(c.caller), WorktreeID: wt, Items: []core.ApprovalItem{row}, At: now, MCP: true})
			if card, ok = a.heldCardOf(c); !ok {
				done = &heldOutcome{text: "bento could not put the call on a card", decision: mcp.DecisionRejected}
				return
			}
		}
		cardID = card.ID
		if !card.Open() && !card.Running() {
			o := a.heldDecided(card)
			done = &o
			return
		}
		a.apply(now, core.HeldCallOpen{CardID: card.ID})
		woken = a.addWaiter(card.ID)
		words = "Waiting for you in bento: approve " + a.callerWord(c.caller) + "'s call of " + c.server + " · " + c.tool.Name
	}); err != nil {
		return heldOutcome{text: err.Error()}
	}
	if done != nil {
		return *done
	}
	wait(words)
	for {
		resume := agent.Wait(ctx)
		select {
		case <-woken:
		case <-ctx.Done():
		case <-a.closing.Done():
			resume()
			return heldOutcome{card: cardID, text: errClosing.Error(), decision: mcp.DecisionCallEnded}
		}
		resume()
		agent.Turn(ctx, "~card"+string(cardID))
		var out *heldOutcome
		if err := a.onLoop(context.WithoutCancel(ctx), func() {
			a.dropWaiter(cardID, woken)
			card, ok := a.State.Card(cardID)
			switch {
			case !ok:
				out = &heldOutcome{card: cardID, text: "The card for this call is gone: it did not run.", decision: mcp.DecisionWithdrawn}
			case ctx.Err() != nil:
				out = &heldOutcome{card: cardID, text: ctx.Err().Error(), decision: mcp.DecisionCallEnded}
				if !card.Delivered && len(a.conc.waiters[cardID]) == 0 {
					a.apply(a.now(), core.CallerAway{CardID: cardID})
				}
			case !card.Open() && !card.Running():
				o := a.heldDecided(card)
				out = &o
			default:
				woken = a.addWaiter(cardID)
			}
		}); err != nil {
			return heldOutcome{card: cardID, text: err.Error(), decision: mcp.DecisionCallEnded}
		}
		if out != nil {
			return *out
		}
	}
}

func (a *App) heldCardOf(c heldCall) (core.ApprovalCard, bool) {
	key := heldKey(c.server, c.tool.Name, c.args)
	for i := len(a.State.Approvals) - 1; i >= 0; i-- {
		card := a.State.Approvals[i]
		if card.Caller != c.caller || !card.MCP || card.Delivered || len(card.Items) != 1 {
			continue
		}
		if card.Items[0].Param(paramCallKey) == key {
			return card, true
		}
	}
	return core.ApprovalCard{}, false
}

func (a *App) heldDecided(card core.ApprovalCard) heldOutcome {
	out := heldOutcome{card: card.ID}
	it := card.Items[0]
	switch card.State {
	case core.CardDone:
		out.run, out.decision = it.Result == core.ResultDone, mcp.DecisionApproved
		if card.Edited {
			out.decision = mcp.DecisionEdited
		}
		out.args = argsOf(it)
		out.result = a.mcpx.answers[card.ID]
		out.answer = it.Out[core.MCPOutAnswer]
		delete(a.mcpx.answers, card.ID)
		if it.Result != core.ResultDone {
			out.run, out.text = false, "The user approved the call, but it failed: "+it.Error
		}
	case core.CardRejected:
		out.text, out.decision = "The user didn't allow this call: it did not run. They may say why in chat; ask them before trying it again.", mcp.DecisionRejected
	case core.CardRevising:
		text := "The user sent this call back without running it."
		if card.Note != "" {
			text += " Their note: " + card.Note
		}
		if it.Suggestion != "" {
			text += " On it: " + it.Suggestion
		}
		out.text, out.decision = text+" Change it as they ask and call the tool again.", mcp.DecisionSentBack
	default:
		why := "the card was withdrawn"
		if card.Note != "" {
			why = card.Note
		}
		out.text, out.decision = "This call did not run: "+why+".", mcp.DecisionWithdrawn
	}
	a.apply(a.now(), core.CardDelivered{CardID: card.ID})
	return out
}

const (
	paramServer  = core.MCPParamServer
	paramTool    = core.MCPParamTool
	paramTier    = core.MCPParamTier
	paramURL     = "url"
	paramCallKey = "call"
	argPrefix    = "arg."
)

func heldKey(server, tool string, args json.RawMessage) string {
	var v any
	_ = json.Unmarshal(args, &v)
	b, _ := json.Marshal(v)
	return server + "\x00" + tool + "\x00" + string(b)
}

func mcpRow(c heldCall) (core.ApprovalItem, error) {
	var args map[string]json.RawMessage
	if len(c.args) > 0 && string(c.args) != "null" {
		if err := json.Unmarshal(c.args, &args); err != nil {
			return core.ApprovalItem{}, fmt.Errorf("the call's arguments aren't an object: %w", err)
		}
	}
	p := map[string]string{paramServer: c.server, paramTool: c.tool.Name, paramTier: c.tool.Tier.Words(), paramURL: c.url, paramCallKey: heldKey(c.server, c.tool.Name, c.args),
		core.MCPParamWhy: c.why}
	if c.tool.Description != "" {
		p[core.MCPParamDescription] = c.tool.Description
	}
	if c.yours {
		p[core.MCPParamYours] = "true"
	}
	var editable []string
	for _, k := range slices.Sorted(maps.Keys(args)) {
		var s string
		if json.Unmarshal(args[k], &s) != nil {
			s = string(args[k])
		}
		p[argPrefix+k] = s
		editable = append(editable, argPrefix+k)
	}
	title := c.server + " · " + c.tool.Name
	if c.tool.Title != "" {
		title = c.tool.Title + " · " + title
	}
	detail, _ := argsInFull(c.args)
	return core.ApprovalItem{Kind: core.KindMCPCall, Title: title, Detail: detail, Params: p, Editable: editable}, nil
}

func argsOf(it core.ApprovalItem) json.RawMessage {
	var orig map[string]json.RawMessage
	if parts := strings.SplitN(it.Param(paramCallKey), "\x00", 3); len(parts) == 3 {
		_ = json.Unmarshal([]byte(parts[2]), &orig)
	}
	out := map[string]json.RawMessage{}
	for k, v := range it.Params {
		name, ok := strings.CutPrefix(k, argPrefix)
		if !ok {
			continue
		}
		var s string
		if was, sent := orig[name]; sent && json.Unmarshal(was, &s) != nil && json.Valid([]byte(v)) {
			out[name] = json.RawMessage(v)
			continue
		}
		out[name], _ = json.Marshal(v)
	}
	b, _ := json.Marshal(out)
	return b
}

func (a *App) executeMCP(now time.Time, card core.ID, it core.ApprovalItem, done rowDone) {
	p, ok := a.mcpRT().pane(card2caller(a, card))
	var t mcp.Target
	if ok {
		t, ok = p.targets[it.Param(paramServer)]
	}
	if !ok {
		done.onErr(errors.New("the agent no longer reaches " + it.Param(paramServer) + " through bento (it restarted)"))
		return
	}
	args := argsOf(it)
	proxy := a.mcpRT().proxy
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		res, err := proxy.Call(ctx, t, it.Param(paramTool), args)
		a.post(func() {
			if err != nil {
				done.onErr(err)
				return
			}
			if a.mcpx.answers == nil {
				a.mcpx.answers = map[core.ID]json.RawMessage{}
			}
			a.mcpx.answers[card] = res
			r := rowResult{Out: map[string]string{core.MCPOutAnswer: mcpAnswerText(res)}}
			if ok, why := mcpResultOK(res); !ok {
				r.Note = why
			}
			done(r)
		})
	})
}

func card2caller(a *App, card core.ID) core.ID {
	c, _ := a.State.Card(card)
	return c.Caller
}

const mcpAnswerMax = 16 << 10

func mcpAnswerText(res json.RawMessage) string {
	var r struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	var parts []string
	if json.Unmarshal(res, &r) == nil {
		for _, c := range r.Content {
			if c.Type == "text" && c.Text != "" {
				parts = append(parts, c.Text)
			}
		}
	}
	text := strings.Join(parts, "\n")
	if text == "" {
		text = string(res)
	}
	if len(text) > mcpAnswerMax {
		text = strings.ToValidUTF8(text[:mcpAnswerMax], "") + "… (cut)"
	}
	return text
}

func mcpResultOK(res json.RawMessage) (bool, string) {
	var r struct {
		IsError bool `json:"isError"`
	}
	_ = json.Unmarshal(res, &r)
	if r.IsError {
		return false, "the tool said it failed"
	}
	return true, ""
}

func (a *App) askHook(ctx context.Context, pane core.ID, payload []byte) []byte {
	call, ok := agent.ParseMCPCall(payload)
	if !ok {
		return nil
	}
	if pane == core.CallerConcierge && call.Server == "bento" && (call.Tool == "read_project_file" || call.Tool == "search_project_files") {
		return a.askConciergeProjectRead(ctx, call)
	}
	rule := a.mcpAskRule(pane, call)
	if !rule.known {
		return a.askJoined(ctx, pane, call)
	}
	if !rule.asked {
		return nil
	}
	p, why, tool, listed, book, perm := rule.p, rule.why, rule.tool, rule.listed, rule.book, rule.perm
	switch {
	case perm.Off():
		a.logAsked(pane, p, call, mcp.Entry{Write: true, Decision: mcp.DecisionOff, Error: "turned off"})
		return agent.AskDeny(core.OffWords(perm, call.Tool, book.SpaceName(p.space)))
	case perm.Runs():
		e := mcp.Entry{OK: true, Write: tool.Tier != mcp.ReadOnly || !listed}
		if e.Write {
			e.Decision = mcp.WentThrough(perm.Why)
		}
		a.logAsked(pane, p, call, e)
		return agent.AskAllow()
	}
	text, fields := argsInFull(call.Input)
	ch := make(chan core.MCPAskAnswered, 1)
	var id core.ID
	if err := a.onLoop(ctx, func() {
		now := a.now()
		a.apply(now, core.AskMCPCall{Ask: core.MCPAsk{Caller: pane, SpaceID: p.space, Server: call.Server, Tool: call.Tool, Args: text, Fields: fields,
			Description: tool.Description, Asks: perm.Why, Why: why, Mark: mcpMark(tool, listed), Yours: p.yours[call.Server], At: now}})
		asks := a.State.MCPAsksOf(pane)
		if len(asks) == 0 {
			return
		}
		id = asks[len(asks)-1].ID
		r := a.mcpRT()
		if r.asks == nil {
			r.asks = map[core.ID]chan core.MCPAskAnswered{}
		}
		r.asks[id] = ch
	}); err != nil {
		return agent.AskUnanswered()
	} else if id == "" {
		return nil
	}
	select {
	case ans := <-ch:
		switch {
		case ans.Ended:
			a.logAsked(pane, p, call, mcp.Entry{OK: true, Write: true, Decision: mcp.DecisionInTerminal})
			return agent.AskUnanswered()
		case ans.Allow:
			a.logAsked(pane, p, call, mcp.Entry{OK: true, Write: true, Decision: mcp.DecisionAllowed})
			return agent.AskAllow()
		}
		a.logAsked(pane, p, call, mcp.Entry{Write: true, Decision: mcp.DecisionDenied, Error: mcp.DecisionDenied})
		return agent.AskDeny("The user denied this call in bento: it did not run. Ask them before trying it again.")
	case <-ctx.Done():
		_ = a.onLoop(context.Background(), func() {
			delete(a.mcpRT().asks, id)
			a.apply(a.now(), core.EndMCPAsks{Caller: pane, ID: id})
		})
		return nil
	}
}

type mcpAskRule struct {
	p            *paneMCP
	known, asked bool
	why          string
	tool         mcp.Tool
	listed       bool
	book         core.PermBook
	perm         core.Permission
}

func (a *App) mcpAskRule(pane core.ID, call agent.MCPCall) mcpAskRule {
	var r mcpAskRule
	if r.p, r.known = a.mcpx.pane(pane); !r.known {
		return r
	}
	if r.why, r.asked = r.p.asked[call.Server]; !r.asked {
		return r
	}
	r.tool = mcp.Tool{Name: call.Tool}
	if url := r.p.urls[call.Server]; url != "" {
		if t, ok := a.mcpRT().tools.Tool(url, call.Tool); ok {
			r.tool, r.listed = t, true
		}
	}
	r.book = a.permBook()
	r.perm = r.book.Resolve(core.PermissionCall{Caller: pane, SpaceID: r.p.space, Server: call.Server, Tool: call.Tool,
		Mark: mcpMark(r.tool, r.listed), Yours: r.p.yours[call.Server], Tightened: r.tool.Tightened})
	return r
}

func argsInFull(input json.RawMessage) (string, []core.MCPArg) {
	var args map[string]json.RawMessage
	if json.Unmarshal(input, &args) != nil {
		if len(bytesTrim(input)) == 0 || string(bytesTrim(input)) == "null" {
			return "", nil
		}
		return string(input), []core.MCPArg{{Name: "arguments", Value: string(input)}}
	}
	var lines []string
	var fields []core.MCPArg
	for _, k := range slices.Sorted(maps.Keys(args)) {
		var s string
		if json.Unmarshal(args[k], &s) != nil {
			s = string(args[k])
		}
		fields = append(fields, core.MCPArg{Name: k, Value: s})
		lines = append(lines, k+": "+s)
	}
	return strings.Join(lines, "\n"), fields
}

func bytesTrim(b []byte) []byte { return []byte(strings.TrimSpace(string(b))) }

func (a *App) logAsked(pane core.ID, p *paneMCP, call agent.MCPCall, e mcp.Entry) {
	if p == nil {
		return
	}
	e.At, e.Agent, e.Server, e.Tool, e.Via, e.Args = a.now(), string(pane), call.Server, call.Tool, mcp.ViaAsk, mcp.Redact(call.Input)
	_ = a.mcpRT().log.Append(string(p.worktree), e)
}

func (a *App) waitForSignIn(ctx context.Context, caller core.ID, server, url, tool string, wait mcp.Waiting) error {
	creds := a.mcpRT().creds
	if creds.SignedIn(url) {
		return nil
	}
	ch := make(chan askAnswer, 1)
	again := creds.Stale(url)
	if err := a.onLoop(ctx, func() {
		if ctx.Err() != nil {
			return
		}
		if again {
			a.forgetMCPCredential(url)
		}
		a.apply(a.now(), core.AskMCPSignIn{Caller: caller, Server: server, URL: url, At: a.now(), Tool: tool, Again: again})
		r := a.mcpRT()
		if r.signIns == nil {
			r.signIns = map[string][]signInWaiter{}
		}
		r.signIns[url] = append(r.signIns[url], signInWaiter{caller: caller, ch: ch})
	}); err != nil {
		return err
	}
	if creds.SignedIn(url) {
		return a.onLoop(ctx, func() { a.mcpSignedIn(url) })
	}
	words := "Waiting for you in bento: sign in to " + server
	if again {
		words += " again"
	}
	wait(words)
	select {
	case got := <-ch:
		if ctx.Err() == nil {
			return got.err
		}
		_ = a.onLoop(context.Background(), func() { got.late.lost(a) })
		return ctx.Err()
	case <-ctx.Done():
		_ = a.onLoop(context.Background(), func() { a.signInCallGone(url, caller, ch) })
		return ctx.Err()
	case <-a.closing.Done():
		return errClosing
	}
}

func (a *App) signInCallGone(url string, caller core.ID, ch chan askAnswer) {
	select {
	case got := <-ch:
		got.late.lost(a)
		return
	default:
	}
	r := a.mcpRT()
	r.signIns[url] = slices.DeleteFunc(r.signIns[url], func(w signInWaiter) bool { return w.ch == ch })
	if len(r.signIns[url]) == 0 {
		delete(r.signIns, url)
	}
	if !slices.ContainsFunc(r.signIns[url], func(w signInWaiter) bool { return w.caller == caller }) {
		a.apply(a.now(), core.MCPSignInCallEnded{Caller: caller, URL: url})
	}
}

func (a *App) wakeSignIns(url string, caller core.ID, err error, asked []core.MCPSignIn, late func(core.MCPSignIn) string) {
	r := a.mcpRT()
	calls := map[core.ID][]signInWaiter{}
	var kept []signInWaiter
	for _, w := range r.signIns[url] {
		if caller != "" && w.caller != caller {
			kept = append(kept, w)
			continue
		}
		calls[w.caller] = append(calls[w.caller], w)
	}
	if len(kept) == 0 {
		delete(r.signIns, url)
	} else {
		r.signIns[url] = kept
	}
	for _, s := range asked {
		if caller != "" && s.Caller != caller || late == nil {
			continue
		}
		l := &lateAnswer{caller: s.Caller, text: late(s), calls: len(calls[s.Caller])}
		if l.calls == 0 {
			l.tell(a)
			continue
		}
		for _, w := range calls[s.Caller] {
			w.ch <- askAnswer{err: err, late: l}
		}
		delete(calls, s.Caller)
	}
	for _, ws := range calls {
		for _, w := range ws {
			w.ch <- askAnswer{err: err}
		}
	}
}

func (a *App) signInsOf(url string) []core.MCPSignIn {
	var out []core.MCPSignIn
	for _, w := range a.State.MCP.SignIns {
		if w.URL == url {
			out = append(out, w)
		}
	}
	return out
}

func (a *App) SetMCPKey(url, key string) error {
	store := a.mcpRT().creds.Store
	old, _, _ := store.Get(url)
	cred := mcp.Credential{Key: strings.TrimSpace(key), App: old.App}
	if err := store.Set(url, cred); err != nil {
		return err
	}
	if cred.Key != "" {
		a.post(func() { a.mcpSignedIn(url) })
	}
	return nil
}

func (a *App) SignOutMCP(url string) error {
	creds := a.mcpRT().creds
	creds.Kept(url)
	old, _, _ := creds.Store.Get(url)
	return creds.Store.Set(url, old.SignedOut())
}

func (a *App) mcpSignedIn(url string) {
	a.mcpRT().creds.Kept(url)
	a.forgetMCPCredential(url)
	asked := a.signInsOf(url)
	a.apply(a.now(), core.MCPSignedIn{URL: url})
	a.wakeSignIns(url, "", nil, asked, func(w core.MCPSignIn) string { return core.SignInLate(w, true) })
	a.mcpRT().proxy.SignedIn(url)
}

func (a *App) checkGitHubRead(ctx context.Context, caller core.ID, tool string, args json.RawMessage, reach string, wait mcp.Waiting) error {
	read := mcp.ReadOf(tool, args)
	words := core.GitHubRead{Repo: read.Repo, Area: read.Area, What: read.What, Number: read.Number, Tool: tool}.Act()
	var ch chan askAnswer
	var id core.ID
	var refused error
	var waiting string
	passed := false
	answer, set, main, err := a.githubGrantOf(ctx, caller, read)
	if err != nil {
		return err
	}
	switch {
	case answer == core.GrantYes:
		return nil
	case answer == core.GrantNo:
		return errors.New("The user doesn't let agents " + words + " here.")
	case reach == mcp.ReachPublic && read.Repo == core.EveryOtherRepo:
		return nil
	}
	facts := a.readFacts(ctx, read.Repo, main)
	full, _ := argsInFull(args)
	var owners map[string]int
	ownersKnown := false
	if read.Repo == core.EveryOtherRepo {
		owners, ownersKnown = a.privateOwners(ctx)
	}
	r := core.GitHubRead{Caller: caller, Repo: read.Repo, Area: read.Area, What: read.What, Number: read.Number, Tool: tool, At: a.now(),
		Target: facts.Target, Seen: facts.Seen, Private: facts.Private, TargetSeen: facts.TargetSeen, TargetPublic: facts.TargetPublic, Args: full, Reach: reach, PrivateOwners: owners, PrivateKnown: ownersKnown}
	if t, ok := a.mcpRT().tools.Tool(a.githubMCPURL(), tool); ok {
		r.Description = t.Description
	}
	if !set && core.GitHubDefault(r, a.ownRepo(main, read.Repo)) == core.GrantYes {
		return nil
	}
	if err := a.onLoop(ctx, func() {
		switch answer, _ := a.State.GitHubGrantOf(caller, read.Repo, read.Area, read.Number); answer {
		case core.GrantYes:
			return
		case core.GrantNo:
			refused = errors.New("The user doesn't let agents " + words + " here.")
			return
		}
		if sp, wt, _, ok := a.State.Pane(caller); ok {
			r.SpaceID, r.WorktreeID = sp.ID, wt.ID
		}
		r.Asks = a.State.GitHubAskWhy(r)
		if ctx.Err() != nil {
			refused = ctx.Err()
			return
		}
		now := a.now()
		if a.State.GitHubPassOf(caller, r.Repo, r.Area, r.What, tool, now) {
			a.apply(now, core.UseGitHubPass{Caller: caller, Repo: r.Repo, Area: r.Area, What: r.What, Tool: tool, At: now})
			passed = true
			return
		}
		a.apply(now, core.AskGitHubRead{Read: r})
		for _, x := range a.State.MCP.GitHubReads {
			if x.Caller == caller && x.Repo == r.Repo && x.Area == r.Area && x.What == r.What {
				rt := a.mcpRT()
				if rt.reads == nil {
					rt.reads = map[core.ID][]chan askAnswer{}
				}
				id, ch = x.ID, make(chan askAnswer, 1)
				rt.reads[id] = append(rt.reads[id], ch)
				waiting = "Waiting for you in bento: allow " + a.callerWord(caller) + " to " + x.Act()
			}
		}
	}); err != nil {
		return err
	}
	if passed {
		return nil
	}
	if refused != nil || ch == nil {
		return refused
	}
	wait(waiting)
	select {
	case got := <-ch:
		if ctx.Err() != nil {
			_ = a.onLoop(context.Background(), func() { got.late.lost(a) })
			return ctx.Err()
		}
		if errors.Is(got.err, errReadRefused) {
			return errors.New("The user didn't allow you to " + words + ".")
		}
		return got.err
	case <-ctx.Done():
		_ = a.onLoop(context.Background(), func() { a.readCallGone(id, ch) })
		return ctx.Err()
	case <-a.closing.Done():
		return errClosing
	}
}

func (a *App) privateOwners(ctx context.Context) (map[string]int, bool) {
	r := a.mcpRT()
	r.mu.Lock()
	if r.ownersRead {
		owners := r.owners
		r.mu.Unlock()
		return owners, true
	}
	r.mu.Unlock()
	token := a.currentToken()
	if token == "" {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	owners, err := a.client(token).PrivateRepos(ctx)
	if err != nil {
		return nil, false
	}
	r.mu.Lock()
	r.owners, r.ownersRead = owners, true
	r.mu.Unlock()
	return owners, true
}

func (a *App) searchFound(caller core.ID, tool string, f mcp.Found, now time.Time) {
	noun := core.GitHubRead{Repo: core.EveryOtherRepo, Area: mcp.AreaOf(tool), Tool: tool}.Noun()
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Title:     a.callerWord(caller) + " searched " + noun + " on GitHub and found private ones",
		Body:      core.SearchFoundWords(f.Private, f.Public),
		Open:      core.FocusPane{PaneID: caller},
		OpenLabel: "Show Tab",
	}})
}

func searchReach(c mcp.Call) string {
	if !mcp.SearchTool(c.Tool.Name) || c.Qualified {
		return ""
	}
	return c.Reach
}

var errReadRefused = errors.New("the user didn't allow it")

func (a *App) readCallGone(id core.ID, ch chan askAnswer) {
	select {
	case got := <-ch:
		got.late.lost(a)
		return
	default:
	}
	r := a.mcpRT()
	r.reads[id] = slices.DeleteFunc(r.reads[id], func(c chan askAnswer) bool { return c == ch })
	if len(r.reads[id]) > 0 {
		return
	}
	delete(r.reads, id)
	a.apply(a.now(), core.GitHubReadCallEnded{ID: id})
}

func (a *App) githubGrantOf(ctx context.Context, caller core.ID, read mcp.GitHubCall) (answer core.GrantAnswer, set bool, main string, err error) {
	err = a.onLoop(ctx, func() {
		answer, set = a.State.GitHubGrantOf(caller, read.Repo, read.Area, read.Number)
		if sp, _, _, ok := a.State.Pane(caller); ok {
			main = expandPath(a.Files, sp.Path)
		}
	})
	return answer, set, main, err
}

func (a *App) githubReadAllowed(ctx context.Context, caller core.ID, read mcp.GitHubCall) (bool, error) {
	answer, set, main, err := a.githubGrantOf(ctx, caller, read)
	if err != nil || set {
		return answer == core.GrantYes, err
	}
	facts := a.readFacts(ctx, read.Repo, main)
	facts.Repo = read.Repo
	return core.GitHubDefault(facts, a.ownRepo(main, read.Repo)) == core.GrantYes, nil
}

func (a *App) ownRepo(main, repo string) bool {
	if main == "" {
		return false
	}
	for _, r := range a.remotesOf(main) {
		if strings.EqualFold(r.Repo, repo) {
			return true
		}
	}
	return false
}

func (a *App) readFacts(ctx context.Context, repo, main string) core.GitHubRead {
	var out core.GitHubRead
	if main != "" {
		if r, err := a.repoOf(main); err == nil {
			out.Target = r.String()
		}
	}
	if repo == "" || repo == core.EveryOtherRepo || strings.HasSuffix(repo, "/*") {
		return out
	}
	out.Private, out.Seen = a.repoPrivate(ctx, repo)
	if out.Target != "" {
		private, ok := a.repoPrivate(ctx, out.Target)
		out.TargetSeen, out.TargetPublic = ok, ok && !private
	}
	return out
}

func (a *App) repoPrivate(ctx context.Context, repo string) (private, ok bool) {
	r := a.mcpRT()
	r.mu.Lock()
	v, known := r.private[repo]
	r.mu.Unlock()
	if known {
		return v, true
	}
	token := a.currentToken()
	if token == "" {
		return false, false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	private, err := a.client(token).Private(ctx, repo)
	if err != nil {
		return false, false
	}
	r.mu.Lock()
	if r.private == nil {
		r.private = map[string]bool{}
	}
	r.private[repo] = private
	r.mu.Unlock()
	return private, true
}

func (a *App) handleMCP(now time.Time, e core.Event) {
	switch ev := e.(type) {
	case core.MCPAskAnswered:
		r := a.mcpRT()
		if ch := r.asks[ev.ID]; ch != nil {
			ch <- ev
			delete(r.asks, ev.ID)
		}
	case core.GitHubReadAnswered:
		r := a.mcpRT()
		calls := r.reads[ev.ID]
		delete(r.reads, ev.ID)
		late := &lateAnswer{caller: ev.Caller, text: ev.Late, pass: ev.Pass, calls: len(calls)}
		if len(calls) == 0 {
			late.tell(a)
			return
		}
		var err error
		if !ev.Allowed {
			err = errReadRefused
		}
		for _, ch := range calls {
			ch <- askAnswer{err: err, late: late}
		}
	case core.MCPSignInDismissed:
		a.wakeSignIns(ev.URL, ev.Caller, errors.New("The user chose not to use this server now: go on without it."),
			[]core.MCPSignIn{ev.SignIn}, func(w core.MCPSignIn) string { return core.SignInLate(w, false) })
	case core.SettingsChanged:
		a.syncMCPSettings()
		a.replanMCPSpaces()
	case core.MCPChanged:
		a.syncMCPRules()
		a.syncChangeWords()
	case core.MCPServerDecided:
		delete(a.mcpv.spaces, ev.SpaceID)
		a.RefreshMCPSpacePlan(ev.SpaceID)
	case core.TabClosed:
		for _, id := range ev.PaneIDs {
			a.forgetMCPPane(now, id)
		}
	case core.PaneClosed:
		a.forgetMCPPane(now, ev.PaneID)
	case core.SpaceMCPSaveRequested:
		a.saveSpaceMCP(ev)
	case core.SpaceRulesSaveRequested:
		a.saveSpaceRules(ev)
	case core.SpaceMCPChanged:
		a.syncMCPRules()
	case core.BrowserOpened:
		a.openBrowserWay(ev.Ask)
	case core.BrowserChanged:
		a.closeGoneBrowserWays()
	case core.MacMCPChanged:
		a.replanForMacSwitch()
	case core.WorktreeRemoved:
		log := a.mcpRT().log
		id := string(ev.ID)
		a.background(func() { _ = log.Remove(id) })
	}
}

func (a *App) forgetMCPPane(now time.Time, pane core.ID) {
	a.forgetMCP(pane)
	closed := errors.New("This call didn't run: its tab was closed in bento.")
	r := a.mcpRT()
	for _, x := range a.State.MCP.GitHubReads {
		if x.Caller == pane {
			for _, ch := range r.reads[x.ID] {
				ch <- askAnswer{err: closed}
			}
			delete(r.reads, x.ID)
		}
	}
	for _, w := range a.State.MCP.SignIns {
		if w.Caller == pane {
			a.wakeSignIns(w.URL, pane, closed, nil, nil)
		}
	}
	a.apply(now, core.ForgetMCPCaller{Caller: pane})
}

func (a *App) ReadMCPCalls(worktree core.ID, done func([]mcp.Entry, error)) {
	log := a.mcpRT().log
	a.background(func() {
		calls, err := log.Read(string(worktree))
		a.post(func() { done(calls, err) })
	})
}

func (a *App) MCPTools(url string) []mcp.Tool { return a.mcpRT().tools.Of(url) }

type storedMCP struct{ store secretStore }

func (k storedMCP) Get(url string) (mcp.Credential, bool, error) {
	v, err := k.store.find(mcp.KeychainService, url)
	if errors.Is(err, errNoSecret) {
		return mcp.Credential{}, false, nil
	}
	if err != nil {
		return mcp.Credential{}, false, err
	}
	var c mcp.Credential
	if err := json.Unmarshal([]byte(strings.TrimSpace(v)), &c); err != nil {
		return mcp.Credential{}, false, fmt.Errorf("the %s item %s for %s doesn't read", k.store.where(), mcp.KeychainService, url)
	}
	return c, true, nil
}

func (k storedMCP) Set(url string, c mcp.Credential) error {
	if c.Zero() {
		return k.store.remove(mcp.KeychainService, url)
	}
	b, _ := json.Marshal(c)
	return k.store.add(mcp.KeychainService, url, string(b))
}

type githubStore struct {
	mcp.Store
	url   func() string
	token func() string
}

func (g githubStore) Get(url string) (mcp.Credential, bool, error) {
	if url == g.url() {
		tok := g.token()
		return mcp.Credential{Key: tok}, tok != "", nil
	}
	return g.Store.Get(url)
}

func (g githubStore) Set(url string, c mcp.Credential) error {
	if url == g.url() {
		return errors.New("the built-in GitHub uses your GitHub sign-in (Pull Requests window)")
	}
	return g.Store.Set(url, c)
}

func (a *App) setPaneCommand(pane core.ID, lines []core.CommandLine, wrapped bool) {
	if _, _, _, ok := a.State.Pane(pane); ok {
		a.apply(a.now(), core.SetPaneCommand{PaneID: pane, Lines: lines, Wrapped: wrapped, Bento: a.AppVersion})
	}
}

func (a *App) askJoined(ctx context.Context, pane core.ID, call agent.MCPCall) []byte {
	var ask core.MCPAsk
	if err := a.onLoop(ctx, func() {
		sp, _, p, ok := a.State.Pane(pane)
		if !ok || p.JoinedFrom == "" {
			return
		}
		text, fields := argsInFull(call.Input)
		ask = core.MCPAsk{Caller: pane, SpaceID: sp.ID, Server: call.Server, Tool: call.Tool, Args: text, Fields: fields,
			Asks: remenv.MacOwn(p.JoinedFrom, "rules") + " ask for it", Mark: core.MarkUnknown}
	}); err != nil || ask.Caller == "" {
		return nil
	}
	allow, answered := a.askOnJoinedBar(ctx, pane, ask)
	switch {
	case !answered:
		return nil
	case allow:
		return agent.AskAllow()
	}
	return agent.AskDeny("The user denied this call in bento: it did not run. Ask them before trying it again.")
}

func (a *App) askOnJoinedBar(ctx context.Context, pane core.ID, ask core.MCPAsk) (allow, answered bool) {
	ch := make(chan core.MCPAskAnswered, 1)
	var id core.ID
	if err := a.onLoop(context.WithoutCancel(ctx), func() {
		if ctx.Err() != nil {
			return
		}
		now := a.now()
		ask.At = now
		a.apply(now, core.AskMCPCall{Ask: ask})
		asks := a.State.MCPAsksOf(pane)
		if len(asks) == 0 {
			return
		}
		id = asks[len(asks)-1].ID
		r := a.mcpRT()
		if r.asks == nil {
			r.asks = map[core.ID]chan core.MCPAskAnswered{}
		}
		r.asks[id] = ch
	}); err != nil || id == "" {
		return false, false
	}
	select {
	case ans := <-ch:
		return ans.Allow, !ans.Ended
	case <-ctx.Done():
		_ = a.onLoop(context.Background(), func() {
			delete(a.mcpRT().asks, id)
			a.apply(a.now(), core.EndMCPAsks{Caller: pane, ID: id})
		})
		return false, false
	}
}
