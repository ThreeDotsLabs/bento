package app

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

var freeLocalPort = func() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func (a *App) prepareOpencodeSandbox(s *sandboxStart, l *agent.Launch, m *macSetup) error {
	if s.mcp.in.pane != "" {
		s.mcp.out = a.planMCP(s.mcp.in)
		l.MCPConfig = withServers(l.MCPConfig, s.mcp.out.servers)
		l.AskMCP, l.DenyMCP, l.RepoMCP = s.mcp.out.ask, s.mcp.out.deny, s.mcp.out.repo
	}
	root := filepath.Join(m.d.root, "opencode")
	if err := ownWritable(a.Files, root); err != nil {
		return fileFailed(noMacFolders, err)
	}
	own, err := ownFolder(a.Files, root)
	if err != nil {
		return fileFailed(noMacFolders, err)
	}
	defer own.close()
	dirs := map[string]string{"XDG_DATA_HOME": "data", "XDG_CACHE_HOME": "cache", "XDG_STATE_HOME": "state", "OPENCODE_CONFIG_DIR": "config"}
	for _, env := range []string{"XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "OPENCODE_CONFIG_DIR"} {
		sub, err := own.own(dirs[env])
		if err != nil {
			return fileFailed(noMacFolders, err)
		}
		sub.close()
		m.env = append(m.env, env+"="+filepath.Join(root, dirs[env]))
	}
	from, config := filepath.Dir(agent.OpencodeConfigFile(a.Files)), filepath.Join(root, "config")
	got, err := copyOpencodeSettings(a.Files, from, config, s.sb.Home, s.sb.Skills)
	if err != nil {
		return err
	}
	m.reads = append(m.reads, got.reads...)
	a.proxyOpencodeDeclared(s, l, got.declared)
	reads, writes, left, err := macOpencodeSkills(a.Files, s.agentKind(), config, from, a.terminalCodexHome(), m.home, s.sb.Home, s.sb.Skills, a.skillHoldFor(s.sp, s.sb, s.settings))
	if err != nil {
		return err
	}
	m.reads, m.writes, m.leftOut = append(m.reads, reads...), append(m.writes, writes...), append(m.leftOut, left...)
	m.writes, m.own = append(m.writes, root), append(m.own, root)
	m.env = append(m.env, "OPENCODE_DISABLE_AUTOUPDATE=1")
	program := agent.ResolveOpencode(a.Files)
	if f := strings.Fields(l.Command); len(f) > 0 && strings.HasPrefix(f[0], "/") {
		program = f[0]
	}
	m.readProgram(a.programReads(program, m.home), program)
	port, err := freeLocalPort()
	if err != nil {
		return failedThen("bento couldn't open a port for OpenCode's server.", err)
	}
	l.ServerPort = port
	m.ports = append(m.ports, port)
	return nil
}

func (a *App) proxyOpencodeDeclared(s *sandboxStart, l *agent.Launch, declared []byte) {
	if s.mcp.in.pane == "" {
		return
	}
	a.proxyDeclaredOf(s.ctx, s.paneID, l, declared)
}

func (a *App) proxyDeclaredOf(ctx context.Context, pane core.ID, l *agent.Launch, declared []byte) {
	if len(declared) == 0 || l.HookURL == "" {
		return
	}
	kind := agent.MCPKindOf(l.Kind())
	servers := kind.Servers(nil, declared, "")
	for i := range servers {
		servers[i].Source = mcp.FromSandbox
	}
	var proxied map[string]string
	_ = a.onLoop(ctx, func() {
		proxied = a.proxyDeclared(pane, servers, l.HookURL)
	})
	l.MCPConfig = withServers(l.MCPConfig, kind.Config(proxied))
}

type opencodeCopy struct {
	reads    []string
	declared []byte
}

func copyOpencodeSettings(fsys files.FS, from, to string, mode core.HomeMode, skills core.SkillsMode) (out opencodeCopy, err error) {
	entries, err := fsys.ReadDir(from)
	if err != nil {
		return out, nil
	}
	r, rel, err := inOwn(fsys, to)
	if err != nil {
		return out, err
	}
	defer r.Close()
	sandboxCopy := readOwnJSON(r, filepath.Join(rel, "opencode.json"))
	base := readOwnJSON(r, filepath.Join(rel, opencodeBase))
	merged := false
	for _, e := range entries {
		src, dst := filepath.Join(from, e.Name()), filepath.Join(rel, e.Name())
		if st, err := r.Lstat(dst); err == nil {
			if st.Mode().IsDir() {
				continue
			}
			if err := r.Remove(dst); err != nil {
				return out, err
			}
		}
		if !opencodeSettingComes(e.Name(), mode, skills) {
			continue
		}
		switch e.Name() {
		case "opencode.json", "opencode.jsonc", "config.json":
			b, err := fsys.ReadFile(src)
			if err != nil {
				continue
			}
			var cfg map[string]any
			if json.Unmarshal(agent.StripJSONC(b), &cfg) != nil {
				continue
			}
			dropKeys(cfg)
			name := strings.TrimSuffix(e.Name(), "c")
			if name == "opencode.json" {
				if b, err := json.Marshal(cfg); err == nil {
					_ = replaceInOwn(fsys, to, opencodeBase, b)
				}
				if sandboxCopy != nil {
					mac := cfg
					cfg = merge3(base, cfg, sandboxCopy)
					out.declared = opencodeOwnServers(cfg, mac)
				}
				merged = true
			}
			b, err = json.Marshal(cfg)
			if err != nil {
				return out, err
			}
			if err := replaceInOwn(fsys, to, name, b); err != nil {
				return out, err
			}
		default:
			if e.Name() == "skills" {
				continue
			}
			if err := r.Symlink(src, dst); err != nil {
				return out, err
			}
			out.reads = append(out.reads, src)
		}
	}
	if !merged {
		_ = r.Remove(filepath.Join(rel, opencodeBase))
		if sandboxCopy != nil && mode != core.HomeNone {
			out.declared = opencodeOwnServers(sandboxCopy, nil)
		}
	}
	return out, nil
}

const opencodeBase = ".bento-mac.json"

func macOpencodeSkills(fsys files.FS, kind core.AgentKind, config, from, codexHome, macHome string, home core.HomeMode, mode core.SkillsMode, hold skillHold) (reads, writes, left []string, err error) {
	if hold.fsys == nil {
		hold.fsys = fsys
	}
	claudeHome := filepath.Join(macHome, ".claude")
	var folders []sandbox.SkillsFolder
	if mode != core.SkillsOff {
		folders = skillsFolders(fsys, kind, claudeHome, codexHome, macHome)
		if home != core.HomeNone {
			roots := append(inspect.SkillsRoots(claudeHome, codexHome, macHome), filepath.Join(from, "skills"))
			if own, ok := inspect.Skills(fsys, filepath.Join(from, "skills"), opencodeSkillsAt, roots); ok {
				folders = append(folders, own)
			}
		}
		folders, left = hold.hold(folders)
	}
	source := ""
	for _, f := range folders {
		if f.At == opencodeSkillsAt {
			source = f.Source
		}
	}
	if _, err := linkSkills(fsys, filepath.Join(config, "skills"), source); err != nil {
		return nil, nil, nil, err
	}
	reads, writes = skillsPaths(folders, mode)
	return reads, writes, left, nil
}

const opencodeSkillsAt = ".config/opencode/skills"

func readOwnJSON(r files.Root, name string) map[string]any {
	st, err := r.Lstat(name)
	if err != nil || !st.Mode().IsRegular() {
		return nil
	}
	f, err := r.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil {
		return nil
	}
	var v map[string]any
	if json.Unmarshal(agent.StripJSONC(b), &v) != nil {
		return nil
	}
	return v
}

func merge3(base, mac, own map[string]any) map[string]any {
	out := maps.Clone(mac)
	if out == nil {
		out = map[string]any{}
	}
	for k, v := range own {
		b, inBase := base[k]
		if inBase && reflect.DeepEqual(b, v) {
			continue
		}
		m, inMac := mac[k]
		mo, mok := m.(map[string]any)
		vo, vok := v.(map[string]any)
		if mok && vok {
			bo, _ := b.(map[string]any)
			out[k] = merge3(bo, mo, vo)
			continue
		}
		if !inMac && !inBase || inMac && inBase && reflect.DeepEqual(b, m) {
			out[k] = v
		}
	}
	for k, b := range base {
		if _, kept := own[k]; kept {
			continue
		}
		if m, inMac := mac[k]; inMac && reflect.DeepEqual(b, m) {
			delete(out, k)
		}
	}
	return out
}

func opencodeOwnServers(sandboxCopy, mac map[string]any) []byte {
	ownOf := func(cfg map[string]any) map[string]any {
		out := map[string]any{}
		m, _ := cfg["mcp"].(map[string]any)
		for name, v := range m {
			switch name {
			case "servers":
				if servers, ok := v.(map[string]any); ok {
					maps.Copy(out, servers)
				}
			case "timeout":
			default:
				out[name] = v
			}
		}
		return out
	}
	macs := ownOf(mac)
	own := map[string]any{}
	for name, v := range ownOf(sandboxCopy) {
		if _, ok := macs[name]; !ok {
			own[name] = v
		}
	}
	if len(own) == 0 {
		return nil
	}
	b, _ := json.Marshal(map[string]any{"mcp": map[string]any{"servers": own}})
	return b
}

func opencodeSettingComes(name string, mode core.HomeMode, skills core.SkillsMode) bool {
	if mode == core.HomeNone {
		return false
	}
	return skills != core.SkillsOff || name != "skill" && name != "skills"
}

func dropKeys(v any) {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			switch strings.ToLower(k) {
			case "apikey", "api_key", "token", "accesstoken", "refreshtoken", "headers", "env", "environment",
				"password", "secret", "clientsecret", "authorization", "credentials":
				delete(t, k)
				continue
			}
			dropKeys(x)
		}
	case []any:
		for _, x := range t {
			dropKeys(x)
		}
	}
}

func (a *App) finishOpencodeSandbox(s *sandboxStart, ps core.PaneSandbox) {
	now := a.now()
	l := s.ocLaunch
	profile, env := s.ocProfile, slices.Clone(s.ocEnv)
	wrap := func(setup string) func(term.Options) term.Options {
		return func(o term.Options) term.Options {
			line := o.Args[len(o.Args)-1]
			return term.Options{Command: SandboxExec, Args: []string{"-f", profile, "/bin/sh", "-c", setup + line}, Dir: o.Dir,
				Env: append(slices.Clone(env), o.Env...), OnlyEnv: true}
		}
	}
	l.ServerWrap, l.TerminalWrap = wrap(setupLine(s.macScripts, true)), wrap("")
	delete(a.sbx.starting, s.paneID)
	a.endStartContext(s.paneID)
	ps.Started = now
	a.apply(now, core.SetPaneSandbox{PaneID: s.paneID, Sandbox: ps})
	if a.hooks != nil {
		l.Instructions = a.opencodeInstructions(s.paneID)
	}
	after := func() { a.macSandboxedSession(s) }
	if s.kept != nil {
		a.startKeptServer(now, s.paneID, l, keptServerStart{tok: *s.kept, rel: s.relDir, resume: s.resume, sessionID: s.sessionID, after: after})
		return
	}
	a.startControlledPane(now, s.paneID, l, s.relDir, s.resume, after)
}
