package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/agentinit"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/launchnote"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/opencodebin"
)

const boxOpencodeUp = 10 * time.Minute

func (a *App) opencodeVersion(ctx context.Context) (string, error) {
	return a.agentVersion(ctx, agentRelease{name: "OpenCode", mac: a.macOpencodeVersion, latest: a.opencodeStore().Latest})
}

func (a *App) macOpencodeVersion(ctx context.Context) (string, error) {
	version := a.Sandbox.OpencodeVersion
	if version == "" {
		var err error
		opencode := agent.MacOpencode(a.Files)
		version, err = a.macVersion(ctx, opencode.Path, func(context.Context) (string, error) {
			res := opencode.Check()
			if res.Missing {
				return "", nil
			}
			if res.Err != "" {
				return "", errors.New(res.Err)
			}
			v, _ := agent.OpencodeVersion(res.Version)
			return v, nil
		})
		if err != nil {
			return "", err
		}
	}
	if why := agent.OpencodeTooOld(version); version != "" && why != "" {
		return "", errors.New(why)
	}
	return version, nil
}

func (a *App) opencodeStore() opencodebin.Store {
	store := a.Sandbox.Opencode
	store.Files = a.Files
	if store.Dir == "" {
		store.Dir = filepath.Join(a.sandboxCache(), "opencode")
	}
	return store
}

func (a *App) opencodeForSandbox(ctx context.Context, s *sandboxStart, who sandbox.Whoami, update func(func(*core.PaneSandbox))) (dir, version string, err error) {
	version, err = a.opencodeVersion(ctx)
	if err != nil {
		return "", "", err
	}
	platform, err := opencodebin.Platform(who.Arch)
	if err != nil {
		return "", version, err
	}
	store := a.opencodeStore()
	file, err := once(&a.sbx.flight, "opencode:"+version+":"+platform, func() (string, error) {
		return store.Ensure(ctx, version, platform, func(done, total int64) {
			if total > 0 {
				update(func(p *core.PaneSandbox) {
					p.Progress = fmt.Sprintf("Downloading OpenCode %s for Linux · %d%%", version, done*100/total)
				})
			}
		})
	})
	if err != nil {
		return "", version, err
	}
	return filepath.Dir(file), version, nil
}

func (a *App) opencodeStateOf(spaceID core.ID) string {
	return filepath.Join(a.sandboxCache(), "opencode-state", string(spaceID))
}

func (a *App) opencodeCarriedOf(spaceID core.ID) string {
	return filepath.Join(a.sandboxCache(), "opencode-config", string(spaceID))
}

func carryOpencodeSettings(fsys files.FS, keyless []byte, to string, mode core.HomeMode) (declared []byte, err error) {
	if err := ownWritable(fsys, to); err != nil {
		return nil, err
	}
	r, rel, err := inOwn(fsys, to)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	sandboxCopy := readOwnJSON(r, filepath.Join(rel, "opencode.json"))
	base := readOwnJSON(r, filepath.Join(rel, opencodeBase))
	var mac map[string]any
	if len(keyless) == 0 || json.Unmarshal(keyless, &mac) != nil {
		_ = r.Remove(filepath.Join(rel, opencodeBase))
		if sandboxCopy != nil && mode != core.HomeNone {
			return opencodeOwnServers(sandboxCopy, nil), nil
		}
		return nil, nil
	}
	if err := replaceInOwn(fsys, to, opencodeBase, keyless); err != nil {
		return nil, err
	}
	cfg := mac
	if sandboxCopy != nil {
		cfg = merge3(base, mac, sandboxCopy)
		declared = opencodeOwnServers(cfg, mac)
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	return declared, replaceInOwn(fsys, to, "opencode.json", b)
}

func opencodeBoxSettings(fsys files.FS, from string, mode core.HomeMode, skills core.SkillsMode) (entries []sandbox.HomeEntry, keyless []byte, err error) {
	if mode == core.HomeNone {
		return nil, nil, nil
	}
	es, err := fsys.ReadDir(from)
	if err != nil {
		return nil, nil, nil
	}
	for _, e := range es {
		src := filepath.Join(from, e.Name())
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
			if keyless, err = json.Marshal(cfg); err != nil {
				return nil, nil, err
			}
		default:
			real, err := fsys.EvalSymlinks(src)
			if err != nil {
				continue
			}
			st, err := fsys.Stat(real)
			if err != nil {
				continue
			}
			entries = append(entries, sandbox.HomeEntry{Name: e.Name(), Source: real, Dir: st.IsDir()})
		}
	}
	return entries, keyless, nil
}

func (a *App) opencodeBoot(s *sandboxStart, b *sandbox.Boot) error {
	l := agent.Launch{Files: a.Files, AgentKind: core.AgentOpencode, Command: "opencode", HookURL: s.hookURL, ToolsURL: s.toolsURL, Key: s.key,
		AskMCP: s.mcp.out.ask, DenyMCP: s.mcp.out.deny, RepoMCP: s.mcp.out.repo}
	if s.toolsURL != "" {
		l.MCPConfig = concierge.Config(s.toolsURL)
	}
	l.MCPConfig = withServers(l.MCPConfig, s.mcp.out.servers)
	a.proxyOpencodeDeclared(s, &l, s.ocDeclared)
	config, err := agent.OpencodeConfig(l)
	if err != nil {
		return err
	}
	s.ocPassword = newOpencodePassword()
	b.Env["OPENCODE_PASSWORD"] = s.ocPassword
	if config != "" {
		b.Env["OPENCODE_CONFIG_CONTENT"] = config
	}
	b.Env["XDG_DATA_HOME"] = sandbox.OpencodeData
	_, serverEnv := agent.BoxCommand(s.agentKind(), s.command)
	for _, kv := range serverEnv {
		name, value, _ := strings.Cut(kv, "=")
		b.Env[name] = value
	}
	b.Env["OPENCODE_DISABLE_AUTOUPDATE"] = "1"
	if len(s.ocSettings) > 0 {
		b.Files = append(b.Files, sandbox.BootFile{Path: agentinit.ControlDir + "/config/opencode.json", Mode: 0o600, Content: string(s.ocSettings)})
	}
	b.Agent = sandbox.BootAgent{Kind: string(core.AgentOpencode), Argv: []string{"opencode"}, SessionID: s.sessionID, Resume: s.resume}
	return nil
}

type boxControl struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	srv    io.Closer
}

func (c *boxControl) Close() error {
	c.mu.Lock()
	cancel, srv := c.cancel, c.srv
	c.mu.Unlock()
	cancel()
	if srv != nil {
		return srv.Close()
	}
	return nil
}

func (c *boxControl) set(srv io.Closer, ctx context.Context) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ctx.Err() != nil {
		return false
	}
	c.srv = srv
	return true
}

func (a *App) attachBoxOpencode(s *sandboxStart, sess *session, id string, eng sandbox.Engine) {
	paneID := s.paneID
	l := agent.Launch{Files: a.Files, PaneID: paneID, AgentKind: core.AgentOpencode, Command: cmp.Or(s.command, "opencode"), NoAsking: s.noAsking, Dir: s.startDir,
		SessionID: s.sessionID, Resume: s.resume, ForkFrom: s.forkFrom, Model: a.opencodeStartModel(s.model, s.resume || s.forkFrom != ""), Effort: s.effort,
		FallbackModels: a.opencodeFallbackModels(paneID), SignInsFirst: s.opencodeSignIns}
	if s.forkFrom != "" {
		l.Resume = false
	}
	l.CarryIn = a.carriedFor(paneID, l.ForkFrom)
	hooks := a.hooks
	if hooks != nil {
		l.DecidePermission = hooks.DecidePermission
		l.Instructions = a.opencodeInstructions(paneID)
	}
	start := a.StartBoxOpencode
	if start == nil {
		start = func(ctx context.Context, l agent.Launch, r agent.OpencodeRemote, onEvent func(agent.Event)) (agent.ControlledSession, error) {
			srv, err := agent.StartRemoteOpencode(ctx, l, r, onEvent)
			if err != nil {
				return nil, err
			}
			return srv, nil
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), boxOpencodeUp)
	control := &boxControl{cancel: cancel}
	sess.control = control
	remote := agent.OpencodeRemote{
		Dial: func(ctx context.Context) (io.ReadWriteCloser, error) {
			return eng.ExecPipe(ctx, id, "", []string{sandbox.Helper, agentinit.ControlCommand})
		},
		Password: s.ocPassword,
		Up:       boxOpencodeUp,
	}
	remote.Ended = sess.programDone()
	wake := a.OnOutput
	a.background(func() {
		defer cancel()
		srv, err := start(ctx, l, remote, func(ev agent.Event) {
			if hooks == nil || ev.Hook == agent.HookSessionControl {
				if wake != nil {
					wake()
				}
				return
			}
			ev.PaneID = paneID
			if !hooks.Publish(ev) && wake != nil {
				wake()
			}
		})
		if err == nil && !control.set(srv, ctx) {
			crash.Go("closing a container's OpenCode server", func() { _ = srv.Close() })
			return
		}
		a.post(func() { a.boxOpencodeUp(paneID, sess, l, srv, err) })
	})
}

func (a *App) boxOpencodeUp(paneID core.ID, sess *session, l agent.Launch, srv agent.ControlledSession, err error) {
	if a.sessions.get(paneID) != sess {
		if srv != nil {
			a.background(func() { _ = srv.Close() })
		}
		return
	}
	if err != nil {
		err = a.opencodeStartFailed(sess, err)
		a.apply(a.now(), startFailedKeeping(paneID, err))
		a.agentStartFailed(paneID, err)
		return
	}
	sess.codex = srv
	interruptThroughController(sess)
	snap := srv.Snapshot()
	if core.PlainSessionID(snap.ThreadID) {
		a.apply(a.now(), core.SetPaneSession{PaneID: paneID, SessionID: snap.ThreadID})
	}
	a.claudeStarting(a.now(), paneID, l.Resume, snap.ThreadID)
	if a.hooks != nil {
		a.hooks.Publish(agent.Event{PaneID: paneID, Hook: agent.HookSessionStart, SessionID: snap.ThreadID, Agent: core.AgentOpencode})
	}
}

func ownSandboxCommand(command string) string {
	fields := strings.Fields(core.OwnTypeCommand(command))
	if len(fields) == 0 {
		return ""
	}
	fields[0] = filepath.Base(strings.Trim(fields[0], `"'`))
	return strings.Join(fields, " ")
}

func (a *App) opencodeStartFailed(sess *session, err error) error {
	return opencodeFailedWithNotes(err, sess.screen(), sess.launcherNotes())
}

func opencodeFailedWithNotes(err error, screen string, notes []launchnote.Note) error {
	if n, ok := launchnote.Failed(notes); ok && n.Line != "" && strings.TrimSpace(screen) == "" {
		screen = "bento-server: " + n.Line + "\n"
	}
	return opencodeContainerFailed(err, screen)
}

func opencodeContainerFailed(err error, screen string) error {
	f := &agent.StartFailed{Name: "OpenCode", Program: "opencode", Output: screen, Err: err}
	var own *agent.StartFailed
	switch {
	case errors.As(err, &own):
		f.Err, f.Said = own.Err, own.Said
		if own.Output != "" {
			f.Output = own.Output
		}
	case screen == "":
		return controlledStartWords("OpenCode", err)
	}
	line := said.Why(screen)
	if _, its, ok := strings.Cut(line, "opencode said: "); ok {
		f.Said = its
		return f
	}
	if helper, ok := initsWords(line); ok {
		return outputErr{text: "OpenCode didn't start. " + sentenceCap(fullStop(helper)), out: f.Output, err: err}
	}
	if f.Said == "" {
		f.Said = line
	}
	return f
}

func startFailedKeeping(paneID core.ID, err error) core.SetPaneStart {
	cmd := startFailed(paneID, err)
	cmd.Output = errOutput(err)
	var f *agent.StartFailed
	if cmd.Output == "" && errors.As(err, &f) {
		cmd.Output = f.Output
	}
	return cmd
}

func initsWords(line string) (string, bool) {
	for _, by := range []string{"bento: ", "bento-server: "} {
		if words, ok := strings.CutPrefix(line, by); ok {
			return words, true
		}
	}
	return "", false
}
