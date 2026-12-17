package app

import (
	"encoding/json"
	"net"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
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
		l.AskMCP, l.DenyMCP = s.mcp.out.ask, s.mcp.out.deny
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
	reads, err := copyOpencodeSettings(a.Files, filepath.Dir(agent.OpencodeConfigFile(a.Files)), filepath.Join(root, "config"))
	if err != nil {
		return err
	}
	m.reads = append(m.reads, reads...)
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

func copyOpencodeSettings(fsys files.FS, from, to string) (reads []string, err error) {
	entries, err := fsys.ReadDir(from)
	if err != nil {
		return nil, nil
	}
	r, rel, err := inOwn(fsys, to)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	for _, e := range entries {
		src, dst := filepath.Join(from, e.Name()), filepath.Join(rel, e.Name())
		if st, err := r.Lstat(dst); err == nil {
			if st.Mode().IsDir() {
				continue
			}
			if err := r.Remove(dst); err != nil {
				return nil, err
			}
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
			out, err := json.Marshal(cfg)
			if err != nil {
				return nil, err
			}
			if err := replaceInOwn(fsys, to, strings.TrimSuffix(e.Name(), "c"), out); err != nil {
				return nil, err
			}
		default:
			if err := r.Symlink(src, dst); err != nil {
				return nil, err
			}
			reads = append(reads, src)
		}
	}
	return reads, nil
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
	a.startControlledPane(now, s.paneID, l, s.relDir, s.resume, nil)
}
