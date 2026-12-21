package app

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/spacefile"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type mcpViews struct {
	google       googleFiles
	creds        map[string]mcp.CredentialInfo
	credsAt      map[string]time.Time
	reading      map[string]bool
	spaces       map[core.ID]mcp.SpacePlan
	planning     map[core.ID]bool
	facts        map[mcpFactsKey]mcp.ServerFacts
	readingFacts map[mcpFactsKey]bool
	old          []mcp.OldSignIn
	oldRead      bool
	reach        map[string]mcp.Reach
	checking     map[string]bool
	listing      map[string]time.Time
}

func (a *App) MCPReach(url string) (mcp.Reach, bool) {
	r, ok := a.mcpv.reach[url]
	return r, ok
}

func (a *App) MCPChecking(url string) bool { return a.mcpv.checking[url] }

func (a *App) CheckMCPServer(url string) {
	v := &a.mcpv
	if url == "" || v.checking[url] {
		return
	}
	if v.checking == nil {
		v.checking = map[string]bool{}
	}
	v.checking[url] = true
	a.background(func() {
		r := mcp.CheckReach(context.Background(), url, a.now())
		a.post(func() {
			delete(v.checking, url)
			if v.reach == nil {
				v.reach = map[string]mcp.Reach{}
			}
			v.reach[url] = r
		})
	})
}

const keychainRetry = 10 * time.Second

func (a *App) MCPCredential(url string) (mcp.CredentialInfo, bool) {
	v := &a.mcpv
	if c, ok := v.creds[url]; ok {
		if c.Unread != "" && a.now().Sub(v.credsAt[url]) > keychainRetry {
			a.readMCPCredential(url)
		}
		return c, true
	}
	a.readMCPCredential(url)
	return mcp.CredentialInfo{}, false
}

func (a *App) readMCPCredential(url string) {
	v := &a.mcpv
	if url == "" || v.reading[url] {
		return
	}
	if v.reading == nil {
		v.reading = map[string]bool{}
	}
	v.reading[url] = true
	creds := a.mcpRT().creds
	store := creds.Store
	a.background(func() {
		cred, _, err := store.Get(url)
		a.post(func() {
			delete(v.reading, url)
			if v.creds == nil {
				v.creds, v.credsAt = map[string]mcp.CredentialInfo{}, map[string]time.Time{}
			}
			info := cred.Info()
			info.Again = (info.Kind == mcp.KeptSignIn || info.Kind == mcp.KeptKey) && creds.Stale(url)
			if err != nil {
				info = mcp.CredentialInfo{Unread: err.Error()}
			}
			v.creds[url], v.credsAt[url] = info, a.now()
		})
	})
}

func (a *App) forgetMCPCredential(url string) {
	delete(a.mcpv.creds, url)
	a.readMCPCredential(url)
}

func (a *App) PasteMCPKey(url, key string) {
	a.background(func() {
		err := a.SetMCPKey(url, key)
		a.post(func() {
			if err != nil {
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "The key wasn't kept", Body: secretWords(err)}})
			}
			a.forgetMCPCredential(url)
		})
	})
}

func (a *App) SignOutMCPServer(url string) {
	a.background(func() {
		err := a.SignOutMCP(url)
		a.post(func() {
			if err != nil {
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "The sign-in wasn't removed", Body: secretWords(err)}})
			}
			a.forgetMCPCredential(url)
		})
	})
}

func secretWords(err error) string {
	var refused *storeRefused
	if errors.As(err, &refused) {
		return refused.words()
	}
	return wordsSentence(said.Of(err))
}

func mcpFailWords(server string, err error) string {
	text := err.Error()
	switch {
	case text == mcp.ErrSignIn.Error():
		return server + " " + text + "."
	case strings.HasPrefix(text, server+" "), strings.HasPrefix(text, server+"'s "):
		if strings.Contains(text, " said: ") {
			return said.Scrub(text)
		}
		return fullStop(said.Scrub(text))
	}
	return wordsSentence(said.Of(err))
}

func wordsSentence(of string) string {
	if strings.HasSuffix(of, " isn't installed here") {
		return of + "."
	}
	return sentenceCase(of)
}

func (a *App) MCPSpacePlan(space core.ID) (mcp.SpacePlan, bool) {
	p, ok := a.mcpv.spaces[space]
	return p, ok
}

func (a *App) RefreshMCPSpacePlan(space core.ID) {
	v := &a.mcpv
	sp, ok := a.State.Space(space)
	if !ok || v.planning[space] || len(sp.Worktrees) == 0 {
		return
	}
	if v.planning == nil {
		v.planning = map[core.ID]bool{}
	}
	v.planning[space] = true
	a.background(func() {
		kind := core.AgentClaude
		if cfg, err := a.agentConfig(sp); err == nil {
			kind = core.AgentKindOf(cfg.Command)
		}
		a.post(func() { a.planMCPSpace(space, kind) })
	})
}

func (a *App) planMCPSpace(space core.ID, kind core.AgentKind) {
	v := &a.mcpv
	sp, ok := a.State.Space(space)
	if !ok || len(sp.Worktrees) == 0 {
		delete(v.planning, space)
		return
	}
	wt := sp.Worktrees[0]
	for _, w := range sp.Worktrees {
		if w.Path == sp.Path {
			wt = w
		}
	}
	sandboxed := sp.Sandbox.On() && core.AgentRunsIn(kind.Name(), sp.Sandbox.Type)
	own := !sandboxed || sp.Sandbox.Type != core.SandboxMac && sp.Sandbox.Home == core.HomeShared
	st := a.mcpStartFor("", sp, wt, kind, expandPath(a.Files, wt.Path), sandboxed, own, codexRouteOf(kind, codexWhere{sandboxed: sandboxed, controlled: a.controlled(kind, kind.Name()), helper: a.keepsCodex(kind, kind.Name())}))
	st.macLocalhost = sandbox.SharesMacLocalhost(sp.Sandbox)
	if st.managed {
		st.sandboxed = false
	}
	st.base = "planned"
	a.background(func() {
		plan := mcp.SpacePlan{Uses: a.planUses(st), Codex: kind == core.AgentCodex, Managed: st.managed, Sandboxed: st.sandboxed, Read: a.now()}
		a.post(func() {
			delete(v.planning, space)
			if v.spaces == nil {
				v.spaces = map[core.ID]mcp.SpacePlan{}
			}
			v.spaces[space] = plan
		})
	})
}

func (a *App) replanMCPSpaces() {
	for id := range a.mcpv.spaces {
		delete(a.mcpv.spaces, id)
		a.RefreshMCPSpacePlan(id)
	}
}

func (a *App) listMCPTools(ctx context.Context, caller core.ID, space, worktree core.ID, s mcp.Server) ([]mcp.Tool, error) {
	t := mcp.Target{Caller: string(caller), Worktree: string(worktree), Space: string(space), Server: s}
	return a.mcpRT().proxy.ListTools(ctx, t)
}

func (a *App) saveSpaceMCP(ev core.SpaceMCPSaveRequested) {
	root := expandPath(a.Files, ev.Path)
	layer := spacefile.Mine
	if ev.Project {
		layer = spacefile.Project
	}
	by, who := a.changeByNow(), cmp.Or(a.actor, analytics.Bento)
	a.background(func() {
		was := readSides(a.Files, root)
		err := spacefile.SetMCP(a.Files, root, layer, ev.MCP, ev.Keys)
		var f spacefile.File
		if err == nil {
			f, err = spacefile.Read(a.Files, root)
		}
		written := readSides(a.Files, root)
		a.post(func() {
			defer a.acting(who)()
			now := a.now()
			a.recordWritten(now, ev.SpaceID, by, was, written)
			if err != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't write " + layer.Rel(), Body: spaceWriteWords(a.State.PlaceNameOfPath(root), root, err) + ".", SpacePath: ev.Path}})
				return
			}
			if _, ok := a.State.Space(ev.SpaceID); ok {
				a.apply(now, core.SetSpaceMCP{SpaceID: ev.SpaceID, MCP: f.MCP, Mine: mcpMine(f)})
				delete(a.mcpv.spaces, ev.SpaceID)
				a.RefreshMCPSpacePlan(ev.SpaceID)
			}
		})
	})
}

func (a *App) saveSpaceRules(ev core.SpaceRulesSaveRequested) {
	root := expandPath(a.Files, ev.Path)
	layer := spacefile.Mine
	if ev.Project {
		layer = spacefile.Project
	}
	by, who := a.changeByNow(), cmp.Or(a.actor, analytics.Bento)
	a.background(func() {
		was := readSides(a.Files, root)
		err := spacefile.SetMCPRules(a.Files, root, layer, ev.Rules)
		var f spacefile.File
		if err == nil {
			f, err = spacefile.Read(a.Files, root)
		}
		written := readSides(a.Files, root)
		a.post(func() {
			defer a.acting(who)()
			now := a.now()
			a.recordWritten(now, ev.SpaceID, by, was, written)
			if err != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't write " + layer.Rel(), Body: spaceWriteWords(a.State.PlaceNameOfPath(root), root, err) + ".\nThe rule holds until bento quits, or until the files are read again.", SpacePath: ev.Path}})
				return
			}
			if _, ok := a.State.Space(ev.SpaceID); ok {
				a.apply(now, core.SetSpaceMCP{SpaceID: ev.SpaceID, MCP: f.MCP, Mine: mcpMine(f)})
				delete(a.mcpv.spaces, ev.SpaceID)
				a.RefreshMCPSpacePlan(ev.SpaceID)
			}
		})
	})
}

func (a *App) migrateMCPRules() {
	type move struct {
		space core.ID
		root  string
		rules []core.MCPToolRule
	}
	var moves []move
	for _, sp := range a.State.Spaces {
		var rules []core.MCPToolRule
		for _, r := range a.State.MCP.Rules {
			if r.SpaceID == sp.ID && r.Tool != "" && r.Rule != core.MCPRuleMark {
				rules = append(rules, core.MCPToolRule{Server: r.Server, Tool: r.Tool, Rule: r.Rule, At: r.At})
			}
		}
		if len(rules) > 0 && sp.Path != "" {
			moves = append(moves, move{space: sp.ID, root: expandPath(a.Files, sp.Path), rules: rules})
		}
	}
	if len(moves) == 0 {
		return
	}
	a.background(func() {
		for _, m := range moves {
			if err := spacefile.SetMCPRules(a.Files, m.root, spacefile.Mine, m.rules); err != nil {
				continue
			}
			f, err := spacefile.Read(a.Files, m.root)
			a.post(func() {
				now := a.now()
				if err == nil {
					a.apply(now, core.SetSpaceMCP{SpaceID: m.space, MCP: f.MCP, Mine: mcpMine(f)})
				}
				a.apply(now, core.ForgetRulesBefore{SpaceID: m.space})
			})
		}
	})
}

func mcpMine(f spacefile.File) []string {
	var out []string
	for _, k := range []string{"through", "hold-writes", "read-only", "not-marked", "destructive", "servers"} {
		if f.IsMine("mcp", k) {
			out = append(out, k)
		}
	}
	return out
}

func (a *App) ListMCPTools(space core.ID, server string) {
	plan, ok := a.mcpv.spaces[space]
	if !ok {
		return
	}
	i := slices.IndexFunc(plan.Uses, func(u mcp.Use) bool { return u.Name == server && u.Remote() })
	if i < 0 {
		return
	}
	s := plan.Uses[i].Server
	if _, ok := a.mcpv.listing[s.URL]; ok {
		return
	}
	if a.mcpv.listing == nil {
		a.mcpv.listing = map[string]time.Time{}
	}
	a.mcpv.listing[s.URL] = a.now()
	wt := core.ID("")
	if sp, ok := a.State.Space(space); ok && len(sp.Worktrees) > 0 {
		wt = sp.Worktrees[0].ID
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, err := a.listMCPTools(ctx, "", space, wt, s)
		a.post(func() {
			delete(a.mcpv.listing, s.URL)
			if err != nil {
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: server + " didn't list its tools", Body: mcpFailWords(server, err)}})
			}
		})
	})
}

func (a *App) MCPListing(url string) bool {
	_, ok := a.mcpv.listing[url]
	return ok
}

func (a *App) MCPListingSince(url string) time.Time { return a.mcpv.listing[url] }

func (a *App) MCPToolRows(space core.ID, x mcp.Use) []mcp.ToolRow {
	r := a.mcpRT()
	var tools []mcp.Tool
	listed := false
	if x.URL != "" {
		tools, listed = r.tools.All(x.URL), r.tools.Listed(x.URL)
	}
	return mcp.RowsOf(a.State, space, x, tools, listed)
}

func (a *App) MCPToolsGen() uint64 { return a.mcpRT().tools.Gen() }

func (a *App) MCPServerCounts(space core.ID, x mcp.Use) (runs, asks, off int) {
	for _, r := range a.MCPToolRows(space, x) {
		switch {
		case r.NotListed:
		case r.Permission.Off():
			off++
		case r.Permission.Runs():
			runs++
		default:
			asks++
		}
	}
	return runs, asks, off
}
