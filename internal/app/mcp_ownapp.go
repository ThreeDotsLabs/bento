package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
)

func (a *App) mcpConfigApp(url string) *mcp.App {
	r := a.mcpRT()
	r.mu.Lock()
	for _, p := range r.panes {
		for _, t := range p.targets {
			if t.Server.URL == url && t.Server.OAuth.Usable() {
				app := *t.Server.OAuth
				r.mu.Unlock()
				return &app
			}
		}
	}
	r.mu.Unlock()
	for _, plan := range a.mcpv.spaces {
		for _, x := range plan.Uses {
			if x.URL == url && x.OAuth.Usable() {
				app := *x.OAuth
				return &app
			}
		}
	}
	return nil
}

func (a *App) MCPSignInApp(url string) mcp.AppAsk {
	config := a.mcpConfigApp(url)
	info, _ := a.MCPCredential(url)
	ask := mcp.AppAsk{Google: mcp.LikelyGoogle(url)}
	if run := a.mcpRT().signing[url]; run != nil {
		if run.fail != nil {
			ask.Needed = ask.Needed || run.fail.NeedsApp()
			ask.Field, ask.Why = run.fail.AppField(), run.fail.Words(run.view.Name)
		}
		ask.Google = ask.Google || run.google
	}
	switch {
	case info.AppID != "" && (info.AppFrom == mcp.AppFromBento || config == nil):
		ask.ClientID, ask.From, ask.Port = info.AppID, info.AppFrom, info.AppPort
		if info.AppSecret {
			ask.Secret, ask.SecretFrom = true, mcp.AppFromBento
		}
		ask.Changed = config != nil && config.ClientID != info.AppID
	case config != nil:
		ask.ClientID, ask.From, ask.Port = config.ClientID, config.From, config.Port
		switch {
		case config.Secret != "":
			ask.Secret, ask.SecretFrom = true, config.From
		case info.AppSecret && info.AppID == config.ClientID:
			ask.Secret, ask.SecretFrom = true, mcp.AppFromBento
		}
	}
	if ask.Port == 0 {
		ask.Port = info.AppPort
	}
	if ask.Port == 0 && config != nil {
		ask.Port = config.Port
	}
	ask.Needed = ask.Needed || ask.ClientID != "" || ask.Google
	if ask.Needed {
		ask.Direct = a.reachedDirect(url)
	}
	return ask
}

func (a *App) reachedDirect(url string) []string {
	var out []string
	for i := range a.State.Spaces {
		sp := &a.State.Spaces[i]
		for j := range sp.Worktrees {
			wt := &sp.Worktrees[j]
			for k := range wt.Tabs {
				t := &wt.Tabs[k]
				for l := range t.Panes {
					p := &t.Panes[l]
					if slices.ContainsFunc(p.MCP, func(u core.MCPServerUse) bool {
						return u.URL == url && u.Route == string(mcp.AsTheAgentHasIt) && u.Why == mcp.WhyNoSandbox
					}) {
						out = append(out, cmp.Or(p.Name, "an agent")+" in "+cmp.Or(t.Title, wt.Branch))
					}
				}
			}
		}
	}
	return out
}

func (a *App) SignInMCPWith(url string, typed mcp.App) {
	typed.From = mcp.AppFromBento
	if config := a.mcpConfigApp(url); config != nil && config.ClientID == typed.ClientID && typed.Secret == "" {
		typed.From = config.From
	}
	r := a.mcpRT()
	if r.typed == nil {
		r.typed = map[string]mcp.App{}
	}
	r.typed[url] = typed
	a.SignInMCP(url)
}

func (a *App) signInApp(url string, typed, config *mcp.App) (*mcp.App, error) {
	store := a.mcpRT().creds.Store
	cred, _, err := store.Get(url)
	if err != nil && typed == nil {
		return mcp.ChooseApp(nil, nil, config), nil
	}
	if typed.Usable() {
		if typed.Secret == "" && cred.App.Usable() && cred.App.ClientID == typed.ClientID {
			typed.Secret = cred.App.Secret
		}
		typed = mcp.ChooseApp(typed, cred.App, config)
		cred.App = typed
		if serr := store.Set(url, cred); serr != nil {
			return nil, &mcp.SignInFailure{Kind: mcp.FailLocal, Detail: secretFailed("bento couldn't keep the app in the Keychain", serr)}
		}
	}
	return mcp.ChooseApp(typed, cred.App, config), nil
}

func (a *App) keepSignIn(url string, tok mcp.Token, app *mcp.App) error {
	return a.mcpRT().creds.Store.Set(url, mcp.Credential{OAuth: &tok, App: app})
}

func failureKind(err error) *mcp.SignInFailure {
	var f *mcp.SignInFailure
	if errors.As(err, &f) {
		return f
	}
	return nil
}

func (a *App) KeepMCPApp(url string, app mcp.App) {
	store := a.mcpRT().creds.Store
	a.background(func() {
		cred, _, err := store.Get(url)
		if err == nil {
			switch {
			case !app.Usable():
				cred.App = nil
			default:
				app.From = mcp.AppFromBento
				if app.Secret == "" && cred.App.Usable() && cred.App.ClientID == app.ClientID {
					app.Secret = cred.App.Secret
				}
				if app.Port == 0 && cred.App.Usable() {
					app.Port = cred.App.Port
				}
				cred.App = &app
			}
			err = store.Set(url, cred)
		}
		a.post(func() {
			if err != nil {
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "The app wasn't kept", Body: secretWords(err)}})
			}
			a.forgetMCPCredential(url)
		})
	})
}

func (a *App) serveSandboxServers(pane core.ID, w http.ResponseWriter, req *http.Request) {
	var in agent.SandboxServers
	data, err := io.ReadAll(io.LimitReader(req.Body, 1<<20))
	if err != nil || json.Unmarshal(data, &in) != nil {
		http.Error(w, "invalid servers", http.StatusBadRequest)
		return
	}
	raw, _ := json.Marshal(in.Servers)
	servers := mcp.ParseServers(raw, mcp.FromSandbox)
	base := "http://" + req.Host + strings.TrimSuffix(req.URL.Path, agent.MCPSandboxPath)
	out := agent.SandboxProxied{Servers: map[string]any{}}
	_ = a.onLoop(req.Context(), func() {
		out.Servers = agent.MCPKindOf(core.AgentClaude).Config(a.proxyDeclared(pane, servers, base))
	})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func (a *App) proxyDeclared(pane core.ID, servers []mcp.Server, base string) map[string]string {
	proxied := map[string]string{}
	r := a.mcpRT()
	old, ok := r.pane(pane)
	if !ok {
		return proxied
	}
	if _, bound := a.tunnelRuleOfPane(pane); !bound {
		return proxied
	}
	var fresh []mcp.Server
	for _, s := range servers {
		if _, taken := old.targets[s.Name]; !taken && s.Remote() {
			fresh = append(fresh, s)
		}
	}
	uses := mcp.Plan(fresh, mcp.Facts{Sandboxed: true, OwnConfig: true, Settings: old.settings})
	p := *old
	p.targets, p.urls = maps.Clone(old.targets), maps.Clone(old.urls)
	if p.targets == nil {
		p.targets = map[string]mcp.Target{}
	}
	if p.urls == nil {
		p.urls = map[string]string{}
	}
	var shown []core.MCPServerUse
	for _, u := range uses {
		shown = append(shown, useShown(u))
		if u.Route != mcp.ThroughBento {
			continue
		}
		p.targets[u.Name] = mcp.Target{Caller: string(pane), Worktree: string(p.worktree), Space: string(p.space), Server: u.Server, Hold: u.Hold == mcp.HeldByProxy}
		p.urls[mcp.ClaudeName(u.Name)] = u.URL
		proxied[u.Name] = base + agent.MCPProxyPath + u.Name
	}
	r.mu.Lock()
	if r.panes[pane] == old {
		r.panes[pane] = &p
	}
	r.mu.Unlock()
	if _, _, cur, exists := a.State.Pane(pane); exists && len(shown) > 0 {
		a.apply(a.now(), core.SetPaneMCP{PaneID: pane, Uses: append(slices.Clone(cur.MCP), shown...)})
	}
	return proxied
}

func (a *App) serverForbade(t mcp.Target, why mcp.Refusal) {
	r := a.mcpRT()
	key := t.Server.URL + "\x00" + why.Words
	now := a.now()
	if at, ok := r.forbade[key]; ok && now.Sub(at) < 15*time.Minute {
		return
	}
	if r.forbade == nil {
		r.forbade = map[string]time.Time{}
	}
	r.forbade[key] = now
	n := core.Notice{Title: t.Server.Name + " refused a call", Body: why.Words}
	if why.Link != "" {
		n.Open, n.OpenLabel = core.OpenURL{URL: why.Link}, "Enable It ↗"
	}
	a.apply(now, core.AddNotice{Notice: n})
}
