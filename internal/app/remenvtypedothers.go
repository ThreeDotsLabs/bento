package app

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"sync/atomic"

	"github.com/ThreeDotsLabs/bento/internal/adapters/agentinit"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/opencodebin"
)

type remEnvShellOthers struct {
	codex                   *remenv.AgentAccount
	codexID                 core.ID
	codexWhy                string
	providers               []remenv.ProviderAccount
	opencodeID              core.ID
	opencodeWhy             string
	sb                      core.Sandbox
	codexHome, main, remote string
}

func (a *App) remEnvShellOthersOf(paneID core.ID, h core.RemEnv, sp *core.Space, wt core.Worktree, remote string) remEnvShellOthers {
	o := remEnvShellOthers{codexHome: a.terminalCodexHome(), main: macDirOf(a.State, wt.ID), remote: remote}
	var runOn core.Account
	o.codex, o.codexWhy, runOn = a.remEnvCodexAccount(paneID, h)
	if o.codex != nil {
		o.codexID = runOn.ID
	}
	providers, first, missing := a.remEnvOpencodeProviders(paneID, h)
	o.providers, o.opencodeID = providers, first.ID
	if len(providers) == 0 {
		o.opencodeWhy = "OpenCode on " + h.Name + " needs an account's key it holds"
		if len(missing) > 0 {
			o.opencodeWhy = missing[0]
		}
	}
	if sp != nil {
		o.sb = sp.Sandbox
	}
	return o
}

func (a *App) addShellOthers(ctx context.Context, api remenv.API, run *remEnvRun, h core.RemEnv, o remEnvShellOthers, start *remenv.AgentSpec, typed *remEnvTypedShell, tools bool, toolsPort uint32, screen io.Writer) error {
	typed.others = true
	who := sandbox.Whoami{Arch: h.Facts.Arch}
	switch dir := ""; {
	case o.codex == nil:
		typed.codexWhy = o.codexWhy
	case func() bool { dir = a.codexHeld(ctx, who); return dir == "" }():
		typed.codexWhy = "bento had no Codex for Linux on this Mac yet when this shell started: a new shell tab has it"
	default:
		version, _, _, err := a.codexRelease(ctx, who)
		if err != nil {
			typed.codexWhy = err.Error()
			break
		}
		sum, err := a.fileSHA256(filepath.Join(dir, "codex"))
		if err != nil {
			return err
		}
		helper, err := a.fileSHA256(filepath.Join(dir, remenv.CodexHelperName))
		if err != nil {
			return err
		}
		start.CodexVersion, start.CodexSHA256, start.CodexHelperSHA256 = version, sum, helper
		start.CodexSettings = remEnvCodexConfig(core.Pane{}, "", remEnvCodexTrusted(a.Files, o.codexHome, o.main, o.remote))
		start.Providers = append(start.Providers, remenv.ProviderAccount{Provider: remenv.ProviderCodex, Account: o.codex})
		typed.codexAccount, typed.codexDir = o.codexID, dir
	}
	if len(o.providers) == 0 {
		typed.opencodeWhy = o.opencodeWhy
		return nil
	}
	version, err := a.macOpencodeVersion(ctx)
	if err != nil || version == "" {
		typed.opencodeWhy = "this Mac has no OpenCode bento can run there"
		if err != nil {
			typed.opencodeWhy = err.Error()
		}
		return nil
	}
	platform, err := opencodebin.Platform(h.Facts.Arch)
	if err != nil {
		typed.opencodeWhy = err.Error()
		return nil
	}
	store := a.opencodeStore()
	file := store.Path(version, platform)
	if _, err := a.Files.Stat(file); err != nil {
		a.background(func() {
			_, _ = once(&a.sbx.flight, "opencode:"+version+":"+platform, func() (string, error) {
				return store.Ensure(context.Background(), version, platform, func(int64, int64) {})
			})
		})
		typed.opencodeWhy = "bento had no OpenCode for Linux on this Mac yet when this shell started: a new shell tab has it"
		return nil
	}
	prog, err := a.remEnvOpencodeProgram(h)(ctx, screen)
	if err != nil {
		return err
	}
	if there, err := api.HasOpencode(ctx, prog.version, prog.sum); err == nil && !there {
		if err := prog.send(ctx, run, a.RemEnvs.Link, h, screen); err != nil {
			return err
		}
	}
	config, port, err := a.remEnvOpencodeConfig(toolsPort, tools, nil, o.sb)
	if err != nil {
		return err
	}
	if port != 0 && start.ToolsPort == 0 {
		start.ToolsPort = port
	}
	start.OpencodeVersion, start.OpencodeSHA256, start.OpencodeConfig = prog.version, prog.sum, config
	start.Providers = append(start.Providers, o.providers...)
	typed.opencodeAccount = o.opencodeID
	return nil
}

func (a *App) sendShellCodex(ctx context.Context, run *remEnvRun, h core.RemEnv, start remenv.AgentSpec, dir string, screen io.Writer) error {
	codex, err := a.Files.ReadFile(filepath.Join(dir, "codex"))
	if err != nil {
		return err
	}
	codeMode, err := a.Files.ReadFile(filepath.Join(dir, remenv.CodexHelperName))
	if err != nil {
		return err
	}
	fmt.Fprintf(screen, "Sending Codex %s to %s (%s), checked there…\r\n", start.CodexVersion, h.Name, remenv.MB(int64(len(codex)+len(codeMode))))
	l := run.sending("Codex", start.CodexVersion)
	defer l.close()
	link := a.RemEnvs.Link
	return run.sendRetrying(ctx, l, func() error {
		return link.PutCodex(ctx, h.Name, h.Target, start.CodexVersion, codex, start.CodexSHA256, codeMode, start.CodexHelperSHA256, sent(l))
	})
}

func typedOthersOld(h core.RemEnv) string {
	return fmt.Sprintf("that needs bento's server %d on %s: %s", remenvapi.TypedOthersSince, h.Name, core.UpdateRemEnvWay(h.Name))
}

func (s *remEnvTypedShell) startTypedCodex(pane core.ID, sp core.Space, h core.RemEnv, kind core.AgentKind, l agent.Launch, req agent.TypedRequest, done func(agent.TypedLaunch, error)) {
	a := s.a
	profile := ""
	for _, f := range req.Files {
		if name := remenv.CodexProfileOf(f); name != "" {
			profile = name
		}
	}
	if profile == "" {
		done(agent.TypedLaunch{Plain: true, Note: s.withoutWords(kind, s.codexWhy)}, nil)
		return
	}
	tools := h.Tools && a.remEnvToolsOn(sp) && s.toolsPort != 0
	a.setToolScope(pane, a.remEnvToolScope(sp))
	a.apply(a.now(), core.SetPaneAccountRan{PaneID: pane, ID: s.codexAccount})
	a.hooks.Grant(pane, tools)
	toolsURL := ""
	if tools {
		toolsURL = remEnvToolsBase(s.toolsPort) + agent.RemEnvToolsPath
		a.hooks.SetMCPAliases(pane, agent.CodexMCPAliases(concierge.Config(toolsURL), toolsURL))
	}
	t := agent.TypedLaunch{Env: append([]string{"BENTO_PANE_ID=" + string(pane), "BENTO_AGENT=" + kind.Name()}, core.NoTrackEnv(l.NoTrack)...)}
	t.Argv = append([]string{"codex"}, req.Args...)
	t.Argv = append(t.Argv, "--profile", profile)
	if l.Model != "" {
		t.Argv = append(t.Argv, "-c", agent.CodexModelOverride(l.Model))
	}
	if l.Effort != "" {
		t.Argv = append(t.Argv, "-c", agent.CodexEffortOverride(l.Effort))
	}
	t.Argv = append(t.Argv, remEnvCodexArgs("", "", nil, toolsURL, nil, l.NoTrack)...)
	done(t, nil)
}

func (s *remEnvTypedShell) startTypedOpencode(pane core.ID, sp core.Space, h core.RemEnv, kind core.AgentKind, l agent.Launch, req agent.TypedRequest, done func(agent.TypedLaunch, error)) {
	a := s.a
	if !slices.Contains(req.Files, remenv.AgentStartOpencode) || s.term == "" {
		done(agent.TypedLaunch{Plain: true, Note: s.withoutWords(kind, s.opencodeWhy)}, nil)
		return
	}
	oc, _ := agent.ParseTypedOpencode(req.Args)
	tools := h.Tools && a.remEnvToolsOn(sp) && s.toolsPort != 0
	a.setToolScope(pane, a.remEnvToolScope(sp))
	a.apply(a.now(), core.SetPaneAccountRan{PaneID: pane, ID: s.opencodeAccount})
	a.hooks.Grant(pane, tools)
	l, screen := a.typedOpencodeLaunch(pane, l, oc)
	password := newOpencodePassword()
	t := agent.TypedLaunch{Argv: append([]string{remenv.AgentServerPath, agentinit.TypedCommand}, screen...),
		Env: append([]string{"BENTO_PANE_ID=" + string(pane), "BENTO_AGENT=" + kind.Name(), "OPENCODE_PASSWORD=" + password}, core.NoTrackEnv(l.NoTrack)...)}
	sess := a.sessions.get(pane)
	if sess == nil {
		done(asTyped, nil)
		return
	}
	live := new(atomic.Bool)
	live.Store(true)
	sess.typedOpencode = &typedOpencodeRun{live: live, at: a.now(), kept: true}
	sess.titled = false
	now := a.now()
	a.apply(now, core.AttachAgent{PaneID: pane, Name: l.Kind().Name()})
	if ag, ok := a.State.AgentForPane(pane); ok && oc.Prompt != "" {
		_ = a.Dispatch(now, core.QueuePrompt{AgentID: ag.ID, Text: oc.Prompt, At: now})
	}
	done(t, nil)
	link, term, worktree := a.RemEnvs.Link, s.term, l.Dir
	a.attachServerVia(pane, l, agent.KeptServerDial{
		Dial: func(ctx context.Context) (io.ReadWriteCloser, error) {
			return link.AttachControl(remenv.Quietly(ctx), h.Name, h.Target, h.Revision, term)
		},
		Password:   password,
		Up:         remEnvOpencodeUp,
		Ended:      sess.programDone(),
		FromRemEnv: func(ev agent.Event) agent.Event { return remEnvOpencodeEvent(ev, worktree) },
	}, true)
}

func (s *remEnvTypedShell) withoutWords(kind core.AgentKind, why string) string {
	head := "typed in a shell on " + s.h.Name + ", " + kind.Name() + " runs as typed, without bento's status and tools: "
	if why == "" {
		why = "this shell started without bento's " + kind.Display() + " there: a new shell tab has it"
	}
	return head + why
}
