package app

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func macOpencodeFolders(fsys files.FS, root string) ([]string, error) {
	if err := ownWritable(fsys, root); err != nil {
		return nil, err
	}
	own, err := ownFolder(fsys, root)
	if err != nil {
		return nil, err
	}
	defer own.close()
	var env []string
	for _, d := range []struct{ env, name string }{{"XDG_DATA_HOME", "data"}, {"XDG_CACHE_HOME", "cache"}, {"XDG_STATE_HOME", "state"}, {"OPENCODE_CONFIG_DIR", "config"}} {
		sub, err := own.own(d.name)
		if err != nil {
			return nil, err
		}
		sub.close()
		env = append(env, d.env+"="+filepath.Join(root, d.name))
	}
	return env, nil
}

func (a *App) macOpencodeRoot(spaceID core.ID) string {
	return filepath.Join(a.macDirs(spaceID).root, "opencode")
}

func (a *App) macTypedServerDir(spaceID, pane core.ID) string {
	return filepath.Join(a.macOpencodeRoot(spaceID), "control", fileSafe(string(pane)))
}

func (a *App) macTypedPortFile(spaceID, pane core.ID) string {
	return filepath.Join(a.macDirs(spaceID).profiles, strings.ToLower(string(pane))+".opencode-port")
}

func (a *App) macShellOpencode(s *sandboxStart, m *macSetup) {
	portFile := a.macTypedPortFile(s.sp.ID, s.paneID)
	_ = a.Files.Remove(portFile)
	program := agent.ResolveOpencode(a.Files)
	if !filepath.IsAbs(program) || a.SelfBinary == "" || !socketFits(a.macTypedServerDir(s.sp.ID, s.paneID)) {
		return
	}
	root := a.macOpencodeRoot(s.sp.ID)
	if _, err := macOpencodeFolders(a.Files, root); err != nil {
		return
	}
	from, config := filepath.Dir(agent.OpencodeConfigFile(a.Files)), filepath.Join(root, "config")
	got, err := copyOpencodeSettings(a.Files, from, config, s.sb.Home, s.sb.Skills)
	if err != nil {
		return
	}
	skillReads, skillWrites, left, err := macOpencodeSkills(a.Files, core.AgentOpencode, config, from, a.terminalCodexHome(), m.home, s.sb.Home, s.sb.Skills, a.skillHoldFor(s.sp, s.sb, s.settings))
	if err != nil {
		return
	}
	reads := append(got.reads, skillReads...)
	m.writes, m.leftOut = append(m.writes, skillWrites...), append(m.leftOut, left...)
	port, err := freeLocalPort()
	if err != nil {
		return
	}
	if err := a.Files.WriteFile(portFile, []byte(strconv.Itoa(port)), 0o600); err != nil {
		return
	}
	m.reads = append(m.reads, reads...)
	m.writes, m.own = append(m.writes, root), append(m.own, root)
	m.readProgram(a.programReads(program, m.home), program)
	m.readFiles = append(m.readFiles, a.SelfBinary)
	m.ports = append(m.ports, port)
}

func socketFits(dir string) bool {
	return len(filepath.Join(dir, agent.KeptControlSocket)) <= maxSocketPath
}

func readTypedPort(fsys files.FS, file string) int {
	b, err := fsys.ReadFile(file)
	if err != nil || len(b) > 8 {
		return 0
	}
	port, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || port <= 0 || port > 65535 {
		return 0
	}
	return port
}

const typedOpencodeOld = "this shell started before bento could run OpenCode in it, so opencode runs as typed, without bento's status and tools: open a new shell tab to run it as bento's agent"

func (a *App) typedOpencodeMac(ctx context.Context, pane core.ID, sp core.Space, wt core.Worktree, sb core.Sandbox, l agent.Launch, oc agent.TypedOpencode, done func(agent.TypedLaunch, error)) {
	l, screen := a.typedOpencodeLaunch(pane, l, oc)
	st := a.mcpStartFor(pane, sp, wt, l.Kind(), l.Dir, true, sb.Home == core.HomeShared, codexRouteOf(l.Kind(), codexWhere{sandboxed: true}))
	st.base = l.HookURL
	st.macLocalhost = sandbox.SharesMacLocalhost(sb)
	_, _, p, _ := a.State.Pane(pane)
	kept := p.HelperTerm != ""
	self, root, sock, portFile, keptDir, fsys := a.SelfBinary, a.macOpencodeRoot(sp.ID), a.macTypedServerDir(sp.ID, pane), a.macTypedPortFile(sp.ID, pane), a.keptServerDir(pane), a.Files
	a.background(func() {
		port := readTypedPort(fsys, portFile)
		if !filepath.IsAbs(agent.ResolveOpencode(fsys)) {
			a.post(func() { a.typedOpencodeAsTyped(pane, asTyped, done) })
			return
		}
		if port == 0 {
			a.post(func() { a.typedOpencodeAsTyped(pane, agent.TypedLaunch{Plain: true, Note: typedOpencodeOld}, done) })
			return
		}
		out := a.planMCP(st)
		l.MCPConfig = withServers(l.MCPConfig, out.servers)
		l.AskMCP, l.DenyMCP = out.ask, out.deny
		l.ServerPort = port
		env, err := macOpencodeFolders(fsys, root)
		if err != nil {
			err = fileFailed(noMacFolders, err)
		}
		l.Key.Env = append(append(l.Key.Env, env...), "OPENCODE_DISABLE_AUTOUPDATE=1")
		var launch agent.Launch
		var password string
		if err == nil {
			launch, password, err = agent.KeptServerLaunch(l, self, sock, screen...)
		}
		if err == nil {
			err = linkTypedSocket(fsys, keptDir, sock, password, kept)
		}
		a.post(func() {
			a.typedOpencodeHeld(ctx, pane, l, oc.Prompt, typedHeld{launch: launch, password: password, self: self, kept: kept}, err, done)
		})
	})
}

func (a *App) typedOpencodeAsTyped(pane core.ID, t agent.TypedLaunch, done func(agent.TypedLaunch, error)) {
	if _, busy := a.State.AgentForPane(pane); !busy {
		a.hooks.Grant(pane, false)
	}
	done(t, nil)
}

type typedHeld struct {
	launch   agent.Launch
	password string
	self     string
	kept     bool
	answer   *agent.TypedLaunch
}

func linkTypedSocket(fsys files.FS, keptDir, sock, password string, kept bool) error {
	if kept {
		if err := writeKeptPassword(fsys, keptDir, password); err != nil {
			return err
		}
	} else if err := fsys.MkdirAll(keptDir, 0o700); err != nil {
		return err
	}
	link := filepath.Join(keptDir, agent.KeptControlSocket)
	_ = fsys.Remove(link)
	return fsys.Symlink(filepath.Join(sock, agent.KeptControlSocket), link)
}
