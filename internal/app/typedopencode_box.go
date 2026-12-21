package app

import (
	"context"
	"path/filepath"
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/adapters/agentinit"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/opencodebin"
)

func (a *App) opencodeInShell(ctx context.Context, s *sandboxStart, who sandbox.Whoami, f *sandbox.Facts) {
	version, err := a.macOpencodeVersion(ctx)
	if err != nil || version == "" {
		return
	}
	platform, err := opencodebin.Platform(who.Arch)
	if err != nil {
		return
	}
	program := a.opencodeStore().Path(version, platform)
	if st, err := a.Files.Stat(program); err != nil || !st.Mode().IsRegular() || st.Mode()&0o111 == 0 {
		a.background(func() {
			_, _, _ = a.opencodeForSandbox(context.Background(), s, who, func(func(*core.PaneSandbox)) {})
		})
		return
	}
	state := a.opencodeStateOf(s.sp.ID)
	if err := a.Files.MkdirAll(state, 0o700); err != nil {
		return
	}
	carried := a.opencodeCarriedOf(s.sp.ID)
	if err := ownWritable(a.Files, carried); err != nil {
		return
	}
	settings, _, err := opencodeBoxSettings(a.Files, filepath.Dir(agent.OpencodeConfigFile(a.Files)), s.sb.Home, s.sb.Skills)
	if err != nil {
		return
	}
	f.OpencodeBinDir, f.OpencodeState, f.OpencodeSettings, f.OpencodeCarried = filepath.Dir(program), state, settings, carried
	s.ocInShell = true
}

const typedOpencodeNoBuild = "this shell started before bento had OpenCode for Linux, so opencode runs as typed, without bento's status and tools: open a new shell tab to run it as bento's agent"

func (a *App) typedOpencodeBox(ctx context.Context, pane core.ID, sp core.Space, wt core.Worktree, sb core.Sandbox, l agent.Launch, oc agent.TypedOpencode, done func(agent.TypedLaunch, error)) {
	if c, ok := a.sbx.containers[pane]; !ok || c.noOpencode {
		done(agent.TypedLaunch{Plain: true, Note: typedOpencodeNoBuild}, nil)
		return
	}
	_, _, p, _ := a.State.Pane(pane)
	host, _ := a.bentoInContainer(sb)
	tools := a.typedTools(sp, sb)
	tok, mac := a.typedTokens(p, tools)
	base := "http://" + host + ":" + strconv.Itoa(keptPort(mac))
	l.HookURL, l.ToolsURL, l.MCPConfig = tok.HookURL(base), "", ""
	if tools && tok.Tools != "" {
		l.ToolsURL = tok.ToolsURL(base)
		l.MCPConfig = concierge.Config(l.ToolsURL)
	}
	l.Key, _ = a.registerStart(pane, sp, startRegs{kind: l.Kind(), sb: sb, typed: true})
	l, screen := a.typedOpencodeLaunch(pane, l, oc)
	st := a.mcpStartFor(pane, sp, wt, l.Kind(), l.Dir, true, sb.Home == core.HomeShared, codexRouteOf(l.Kind(), codexWhere{sandboxed: true}))
	st.base = l.HookURL
	st.macLocalhost = sandbox.SharesMacLocalhost(sb)
	kept := p.HelperTerm != ""
	keptDir, fsys := a.keptServerDir(pane), a.Files
	a.background(func() {
		out := a.planMCP(st)
		l.MCPConfig = withServers(l.MCPConfig, out.servers)
		l.AskMCP, l.DenyMCP = out.ask, out.deny
		_, keyless, err := opencodeBoxSettings(fsys, filepath.Dir(agent.OpencodeConfigFile(fsys)), sb.Home, sb.Skills)
		if err == nil {
			var declared []byte
			if declared, err = carryOpencodeSettings(fsys, keyless, a.opencodeCarriedOf(sp.ID), sb.Home); err == nil {
				a.proxyDeclaredOf(ctx, pane, &l, declared)
			}
		}
		var config string
		if err == nil {
			config, err = agent.OpencodeConfig(l)
		}
		password := newOpencodePassword()
		if err == nil && kept {
			err = writeKeptPassword(fsys, keptDir, password)
		}
		t := agent.TypedLaunch{Argv: append([]string{sandbox.Helper, agentinit.TypedCommand}, screen...),
			Env: append([]string{"BENTO_PANE_ID=" + string(pane), "BENTO_AGENT=" + l.Kind().Name(), "BENTO_HOOKS=http", "OPENCODE_PASSWORD=" + password,
				"XDG_DATA_HOME=" + sandbox.OpencodeData, "OPENCODE_DISABLE_AUTOUPDATE=1"}, core.NoTrackEnv(l.NoTrack)...)}
		if config != "" {
			t.Env = append(t.Env, "OPENCODE_CONFIG_CONTENT="+config)
		}
		if len(keyless) > 0 {
			t.Env = append(t.Env, agentinit.KeylessEnv+"="+string(keyless))
		}
		a.post(func() {
			a.typedOpencodeHeld(ctx, pane, l, oc.Prompt, typedHeld{launch: l, password: password, kept: kept, answer: &t}, err, done)
		})
	})
}
