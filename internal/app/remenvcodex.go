package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
)

func (a *App) remEnvAgentKind(paneID core.ID, resume bool) core.AgentKind {
	_, kind := a.remEnvContained(paneID, resume)
	return kind
}

func (a *App) remEnvContained(paneID core.ID, resume bool) (words string, kind core.AgentKind) {
	sp, _, _, ok := a.State.Pane(paneID)
	if !ok {
		return "claude", core.AgentClaude
	}
	space, err := a.agentConfig(sp)
	return a.remEnvContainedWith(paneID, resume, space, err)
}

func (a *App) remEnvContainedWith(paneID core.ID, resume bool, space spaceconfig.Agent, spaceErr error) (words string, kind core.AgentKind) {
	sp, _, p, ok := a.State.Pane(paneID)
	if !ok {
		return "claude", core.AgentClaude
	}
	cfg, err := a.paneConfigOf(space, spaceErr, p, resume)
	if err != nil {
		cfg.Command = ""
	}
	if p.AgentPick != "" {
		cfg.Command = p.AgentPick
	}
	sb := commandSandboxOf(p, a.paneSandbox(sp, p))
	sb.Type = core.SandboxDocker
	words, _, kind = a.containedAgent(sb, cfg.Command)
	return words, kind
}

func (a *App) remEnvRanKind(paneID core.ID) core.AgentKind {
	if kind, ok := a.remEnvRanKindRead(paneID); ok {
		return kind
	}
	kind := ranGuessOf(a.remEnvAgentKind(paneID, false))
	a.remEnvsState().ranGuess[paneID] = kind
	return kind
}

func (a *App) remEnvRanKindKnown(paneID core.ID) (core.AgentKind, bool) {
	if kind, ok := a.remEnvRanKindRead(paneID); ok {
		return kind, true
	}
	h := a.remEnvsState()
	if h.guessing[paneID] {
		return "", false
	}
	sp, _, _, ok := a.State.Pane(paneID)
	if !ok {
		return core.AgentClaude, true
	}
	h.guessing[paneID] = true
	a.background(func() {
		space, err := a.agentConfig(sp)
		a.post(func() {
			delete(h.guessing, paneID)
			if _, ok := h.ranGuess[paneID]; !ok {
				_, kind := a.remEnvContainedWith(paneID, false, space, err)
				h.ranGuess[paneID] = ranGuessOf(kind)
			}
		})
	})
	return "", false
}

func (a *App) remEnvRanKindRead(paneID core.ID) (core.AgentKind, bool) {
	_, _, p, ok := a.State.Pane(paneID)
	switch {
	case !ok:
		return core.AgentClaude, true
	case p.AgentRan != "":
		return p.AgentRan, true
	case a.State.AgentTypeOf(p.AgentPick) == core.AgentOpencode:
		return core.AgentOpencode, true
	}
	kind, ok := a.remEnvsState().ranGuess[paneID]
	return kind, ok
}

func (a *App) remEnvCodexAccount(paneID core.ID, h core.RemEnv) (*remenv.AgentAccount, string, core.Account) {
	acct, why := a.remEnvAgentAccount(paneID, h, core.AgentCodex)
	if why == "" && acct == nil {
		why = "Codex on " + h.Name + " needs an account of Codex's: pick one in the tab's Account menu"
	}
	runOn, _, _ := a.State.AccountFor(paneID, core.AgentCodex)
	return acct, why, runOn
}

func ranGuessOf(kind core.AgentKind) core.AgentKind {
	if kind == core.AgentCodex {
		return core.AgentCodex
	}
	return core.AgentClaude
}

func remEnvCodexArgs(resumeID, fork string, own []string, toolsURL string, servers map[string]any, noTrack bool) []string {
	var args []string
	switch {
	case fork != "":
		args = append(args, "fork", fork)
	case resumeID != "":
		args = append(args, "resume", resumeID)
	}
	args = append(args, own...)
	overrides := agent.CodexOverrides(toolsURL, func(ev string) string { return remenv.AgentServerPath + " hook " + ev })
	overrides = append(overrides, core.CodexNoTrack(noTrack)...)
	if len(servers) > 0 {
		envelope, _ := json.Marshal(map[string]any{"mcpServers": servers})
		overrides = append(overrides, agent.CodexMCPOverrides(string(envelope))...)
	}
	overrides = append(overrides, `sandbox_mode="danger-full-access"`)
	for _, o := range overrides {
		args = append(args, "-c", o)
	}
	return append(args, "--no-daemon")
}

func remEnvCodexConfig(p core.Pane, effort, trusted string) string {
	var lines []string
	if trusted != "" {
		lines = append(lines, agent.CodexTrustLine(trusted))
	}
	if p.Model != "" {
		lines = append(lines, agent.CodexModelOverride(p.Model))
	}
	if effort != "" {
		lines = append(lines, agent.CodexEffortOverride(effort))
	}
	return strings.Join(lines, "\n") + "\n"
}

func (a *App) startRemEnvCodex(now time.Time, paneID core.ID, wt core.Worktree, p core.Pane, h core.RemEnv, remote string, own []string, in core.StartedIn, resume bool, had, mode string, ended func(id string, err error), before <-chan struct{}) {
	if mode == "plan" {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Codex on " + h.Name + " starts in its default mode, not Plan",
			Body: "Its task asked for Plan mode, which bento can't set automatically for Codex on a remote environment yet. Switch to Plan in the terminal if needed."}})
	}
	acct, why, runOn := a.remEnvCodexAccount(paneID, h)
	if why != "" {
		a.apply(now, core.SetPaneStart{PaneID: paneID, Error: why})
		ended("", accountCantBeUsed(errors.New(why)))
		return
	}
	a.apply(now, core.SetPaneAccountRan{PaneID: paneID, ID: runOn.ID})
	freshen := a.startKeyBindings(h, runOn)
	fork, forkFile, forkRel := "", "", ""
	var afresh remEnvForkAgain
	if p.Fork != nil && !p.Saved && core.PlainSessionID(p.Fork.Session) {
		file, rel := "", ""
		if !remEnvForkHere(p, wt) {
			file, rel = a.codexRolloutFor(p, p.Fork.Session)
		}
		switch {
		case had != "":
			afresh = remEnvForkAgain{session: p.Fork.Session, macFile: file, macRel: rel, here: remEnvForkHere(p, wt)}
		case remEnvForkHere(p, wt):
			fork = p.Fork.Session
		case file == "":
			why := codexForkMissingWords(p.Fork.Session, h.Name)
			a.apply(now, core.SetPaneStart{PaneID: paneID, Error: why, Conversation: true})
			ended("", errors.New(why))
			return
		default:
			fork, forkFile, forkRel = p.Fork.Session, file, rel
		}
	}
	effort, trustMain, codexHome := a.remEnvEffort(p, resume), macDirOf(a.State, wt.ID), a.terminalCodexHome()
	noTrack := a.State.Settings.AskNotToTrack
	envIn := agentStartEnvIn{kind: sandbox.KindAgent, agent: core.AgentCodex, pane: paneID, session: p.SessionID, gets: runOn.AgentGets(), noTrack: noTrack}
	goesOn := resume || had != ""
	mustResume := a.mustResume(paneID, goesOn)
	spec := remenv.AgentSpec{WorktreeDir: remote, Image: image.Tag(), Args: remEnvCodexArgs("", fork, own, "", nil, noTrack), Docker: h.Docker, ImageUser: remEnvAgentImageUser,
		Volume: wt.AgentFolder(), Account: acct, StartID: newStartID(), Agent: string(core.AgentCodex)}
	if spec.Docker == "" {
		spec.Docker = remenv.AnswerAccount
	}
	if repo, _, err := remEnvWorktreeDirs(h, macDirOf(a.State, wt.ID), wt.Branch); err == nil {
		spec.RepoDir = repo
	}
	var pkgs []string
	tools := false
	toolsPort := remEnvToolsPort()
	var mcpIn *mcpStart
	if sp, _, ok := a.worktreeOf(wt.ID); ok {
		tools = h.Tools && a.remEnvToolsOn(sp)
		a.setToolScope(paneID, a.remEnvToolScope(sp))
		if a.hooks != nil && h.Tools {
			st := a.remEnvMCPStart(paneID, sp, wt, toolsPort, h.MCP, core.AgentCodex)
			mcpIn = &st
		}
		envIn.sb = sp.Sandbox
		spec.Git, spec.NoNetwork, spec.MemoryMB, spec.CPUs = remEnvSandbox(sp.Sandbox, h, spec.Docker)
		spec.Network = remEnvNetRule(sp.Sandbox)
		pkgs = remEnvPackages(sp.Sandbox.Packages)
	} else {
		spec.Git = remenv.GitReadOnly
	}
	if len(pkgs) > 0 {
		spec.Image = image.PackagesTag(image.Tag(), pkgs)
	}
	link := a.RemEnvs.Link
	receiver := a.hooks
	var tokens agent.Tokens
	if receiver != nil {
		tokens = receiver.Issue(paneID, tools)
	}
	var made *startMade
	if fork != "" {
		made = &startMade{dir: remote}
	}
	plain := had == ""
	var run *remEnvRun
	if plain {
		var sp *core.Space
		if s, _, ok := a.worktreeOf(wt.ID); ok {
			sp = &s
		}
		a.beginRemEnvStart(now, paneID, core.AgentCodex, sp, resume)
		run = a.newRemEnvRun(paneID, h, spaceNameOf(sp), wt.Branch, sandbox.KindAgent, goesOn)
	}
	var toolSpace *core.Space
	if sp, _, ok := a.worktreeOf(wt.ID); ok {
		toolSpace = &sp
	}
	toolSettings := a.startSettings(paneID)
	create := func(ctx context.Context, raw remenv.API, screen io.Writer, cols, rows int) (_ string, err error) {
		defer func() { run.failed(err) }()
		if had == "" {
			fresh, release, err := a.remEnvServerFirst(ctx, h, raw, a.startSays(paneID, run))
			if err != nil {
				return "", err
			}
			defer release()
			raw = fresh
		}
		api := run.api(raw)
		if plain {
			screen = startLog{a: a, pane: paneID}
		}
		if err := remEnvOwnKey(h, "Codex", own); err != nil {
			return "", err
		}
		if made != nil {
			defer func() {
				if err != nil && ctx.Err() != nil {
					err = a.undoStart(raw, h, made)
				}
			}()
		}
		run.enter(stepGit, wt.Branch)
		hello, err := api.Hello(ctx)
		if err != nil {
			return "", err
		}
		if !slices.Contains(hello.Capabilities, remenvv1.Accounts_WatchKeys_FullMethodName) {
			return "", fmt.Errorf("Codex on %s needs bento's server %d there.", h.Name, core.RemEnvCodexSince)
		}
		toolsURL := ""
		var servers map[string]any
		if receiver != nil && remEnvServesTools(hello.Capabilities) {
			mcpCfg := ""
			if tools {
				toolsURL = remEnvToolsBase(toolsPort) + agent.RemEnvToolsPath
				mcpCfg = concierge.Config(toolsURL)
			}
			if mcpIn != nil {
				servers = a.planMCP(*mcpIn).servers
				mcpCfg = withServers(mcpCfg, servers)
			}
			if mcpCfg != "" {
				spec.ToolsPort = toolsPort
				a.post(func() {
					if a.hooks != nil {
						a.hooks.SetMCPAliases(paneID, agent.CodexMCPAliases(mcpCfg, toolsURL))
					}
				})
			}
		}
		cfg, err := api.AgentConfig(ctx, spec.Volume)
		if err != nil {
			return "", err
		}
		a.post(func() {
			a.remEnvsState().agentCfg[paneID] = cfg
			if s, ok := a.sessions.lookup(paneID); ok {
				s.pasteMac, s.pasteInside = remenv.RemEnvPath(string(h.ID), path.Join(cfg, "bento-paste")), remenv.AgentPasteDir
			}
		})
		if had != "" {
			if runs, err := a.keptRuns(ctx, api, h, paneID, had, cols, rows); err != nil {
				return "", err
			} else if runs {
				a.attachRemEnvHooks(h, paneID, had, receiver, tokens)
				if spec.ToolsPort != 0 {
					a.attachRemEnvTools(h, paneID, had, receiver, tokens)
				}
				return had, nil
			}
			var sp *core.Space
			if s, _, ok := a.worktreeOf(wt.ID); ok {
				sp = &s
			}
			if run, err = a.remEnvStartAfresh(ctx, paneID, h, core.AgentCodex, sp, wt.Branch); err != nil {
				return "", err
			}
			plain, resume = true, true
			fresh, release, err := a.remEnvServerFirst(ctx, h, raw, a.startSays(paneID, run))
			if err != nil {
				return "", err
			}
			defer release()
			raw = fresh
			api = run.api(raw)
			screen = startLog{a: a, pane: paneID}
			run.enter(stepGit, wt.Branch)
			again, err := afresh.decide(ctx, p.SessionID, func(ctx context.Context, id string) (bool, error) {
				return remEnvCodexRollout(ctx, api, path.Join(cfg, "codex"), id)
			})
			if err != nil {
				return "", err
			}
			if again.missing {
				why := codexForkMissingWords(afresh.session, h.Name)
				a.post(func() { a.apply(a.now(), core.SetPaneStart{PaneID: paneID, Error: why, Conversation: true}) })
				return "", errors.New(why)
			}
			if again.fork {
				fork, forkFile, forkRel = afresh.session, again.file, ""
				if again.file != "" {
					forkRel = afresh.macRel
				}
			}
		}
		if err := remEnvNetHeldNow(ctx, raw, spec.Network, h); err != nil {
			return "", err
		}
		if err := api.MakeDir(ctx, path.Join(cfg, "codex")); err != nil && !errors.Is(err, fs.ErrExist) {
			return "", err
		}
		fmt.Fprintf(screen, "Readying bento's sandbox image on %s (built there once)…\r\n", h.Name)
		run.enter(stepImage, "built there once")
		if err := api.PrepareImage(ctx, image.Tag(), image.Dockerfile(), spec.Docker, a.remEnvBuildLines(paneID, screen, "bento's image")); err != nil {
			return "", a.remEnvNoDocker(h.ID, err)
		}
		if len(pkgs) > 0 {
			fmt.Fprintf(screen, "Adding the space's packages on %s: %s…\r\n", h.Name, strings.Join(pkgs, ", "))
			if err := api.PrepareImage(ctx, spec.Image, image.PackagesDockerfile(image.Tag(), pkgs), spec.Docker, a.remEnvBuildLines(paneID, screen, "the space's packages")); err != nil {
				return "", a.remEnvNoDocker(h.ID, err)
			}
		}
		if toolSpace != nil {
			if len(toolSpace.Sandbox.Toolchains) > 0 {
				run.enter(stepTools, "")
			}
			if spec.ToolsLock, spec.Tools, err = a.remEnvSpaceTools(ctx, api, h, *toolSpace, toolSettings, spec.Image, spec.Docker, screen, true); err != nil {
				a.askRemEnvScripts(paneID, err, plain)
				return "", err
			}
		}
		fmt.Fprintf(screen, "Readying Codex for %s…\r\n", h.Name)
		run.enter(stepCodex, "")
		dir, version, err := a.codexForSandbox(withBoard(ctx, run.boardOf()), sandbox.Whoami{Arch: h.Facts.Arch}, func(func(*core.PaneSandbox)) {})
		if err != nil {
			return "", err
		}
		program := filepath.Join(dir, "codex")
		sum, err := a.fileSHA256(program)
		if err != nil {
			return "", err
		}
		spec.CodexVersion, spec.CodexSHA256 = version, sum
		helper := filepath.Join(dir, remenv.CodexHelperName)
		if spec.CodexHelperSHA256, err = a.fileSHA256(helper); err != nil {
			return "", err
		}
		spec.Cols, spec.Rows = cols, rows
		run.enter(stepVolumes, "")
		resumeID := ""
		if fork == "" && goesOn && core.PlainSessionID(p.SessionID) {
			there, err := remEnvCodexRollout(ctx, api, path.Join(cfg, "codex"), p.SessionID)
			if err != nil {
				return "", err
			}
			switch {
			case there:
				resumeID = p.SessionID
			case mustResume:
				gone := p.SessionID + " isn't in its folder on " + h.Name + ", so it can't be resumed there; bento starts no new one in its place"
				a.post(func() { a.apply(a.now(), conversationGone(paneID, core.AgentCodex, gone)) })
				return "", errors.New("codex's conversation " + gone)
			}
		}
		spec.Args = remEnvCodexArgs(resumeID, fork, own, toolsURL, servers, noTrack)
		settings := remEnvCodexConfig(p, effort, remEnvCodexTrusted(a.Files, codexHome, trustMain, remote))
		if slices.Contains(hello.Capabilities, remenvapi.AgentsCodexProfile) {
			spec.CodexSettings = settings
		} else if err := api.WriteFile(ctx, path.Join(cfg, "codex", "bento-config.toml"), []byte(settings), 0o600); err != nil {
			return "", remEnvStepFailed("Codex's settings weren't put on "+h.Name, err)
		}
		if forkFile != "" {
			b, err := readTranscript(a.Files, forkFile)
			if err != nil {
				return "", remEnvStepFailed("The conversation it goes on with wasn't read", err)
			}
			to := path.Join(cfg, "codex", forkRel)
			if err := api.MakeDir(ctx, path.Dir(to)); err != nil && !errors.Is(err, fs.ErrExist) {
				return "", err
			}
			made.madeIfNew(ctx, raw, "the conversation's copy", to)
			fmt.Fprintf(screen, "Copying the conversation to %s (%s)…\r\n", h.Name, remenv.MB(int64(len(b))))
			if _, err := a.sendConversation(ctx, raw, paneID, h, fork, to, b, 0); err != nil {
				return "", remEnvStepFailed("The conversation wasn't copied to "+h.Name, err)
			}
		}
		a.withSpaceEnv(hello.Capabilities, envIn, &spec)
		if made != nil {
			made.mu.Lock()
			made.asked = true
			made.mu.Unlock()
		}
		run.enter(stepContainer, "")
		if err := a.freshenRemEnvKeys(ctx, api, h, freshen); err != nil {
			return "", err
		}
		asks, err := a.startGateThere(ctx, paneID, in)
		if err != nil {
			return "", err
		}
		if asks {
			spec.Args = agent.AskingArgs(core.AgentKind(spec.Agent), spec.Args)
		}
		run.enter(core.StepContainerStarting, "")
		started := run.call("start", "starting the container")
		id, err := api.StartAgent(ctx, spec)
		started(err)
		if errors.Is(err, remenv.ErrNoClaude) {
			codex, rerr := a.Files.ReadFile(program)
			if rerr != nil {
				return "", rerr
			}
			codeMode, rerr := a.Files.ReadFile(helper)
			if rerr != nil {
				return "", rerr
			}
			fmt.Fprintf(screen, "Sending Codex %s to %s (%s), checked there…\r\n", version, h.Name, remenv.MB(int64(len(codex)+len(codeMode))))
			l := run.sending("Codex", version)
			serr := run.sendRetrying(ctx, l, func() error {
				return link.PutCodex(ctx, h.Name, h.Target, version, codex, spec.CodexSHA256, codeMode, spec.CodexHelperSHA256, sent(l))
			})
			l.close()
			if serr != nil {
				return "", serr
			}
			id, err = api.StartAgent(ctx, spec)
		}
		if err != nil {
			return "", err
		}
		if made != nil {
			made.mu.Lock()
			made.term = id
			made.mu.Unlock()
		}
		a.noteStartedUnder(paneID, hello.VersionOf())
		fmt.Fprintf(screen, "Starting Codex in a container on %s…\r\n", h.Name)
		run.started()
		if plain {
			a.post(func() { a.claudeStarting(a.now(), paneID, resume, "") })
		}
		a.attachRemEnvHooks(h, paneID, id, receiver, tokens)
		if spec.ToolsPort != 0 {
			a.attachRemEnvTools(h, paneID, id, receiver, tokens)
		}
		return id, nil
	}
	create = a.acrossDrops(paneID, h, made, create)
	var waitFresh func(ctx context.Context) (remenv.API, func(), error)
	if made != nil {
		waitFresh = a.waitFirstLink(paneID, h)
	}
	create = a.remEnvStartFails(paneID, a.remEnvCancellable(paneID, afterReplaced(before, h.Name, create)))
	s := a.serverTerminalStopping(paneID, h, a.paneGrid(paneID, had != ""), a.noteCancel(paneID, create), a.keepRemEnvPaneTerm(paneID, h), a.remEnvPaneLink(paneID), waitFresh, ended, a.remEnvStartStops(paneID, h.Name, "codex", had != ""))
	if s == nil {
		return
	}
	sess := &session{term: s, started: now, remEnvCodex: true}
	a.attachRun(sess, paneID, core.AgentCodex)
	a.sessions.put(paneID, sess)
}

func (a *App) codexRolloutFor(p core.Pane, id string) (file, rel string) {
	if p.Fork != nil {
		if remEnv, _, ok := remenv.SplitRemEnvPath(p.Fork.Dir); ok {
			tree := a.remEnvCodexTree(core.ID(remEnv))
			wt, found := a.worktreeAt(p.Fork.Dir)
			if tree == "" || !found {
				return "", ""
			}
			file, rel, err := codexRolloutOnlyIn(a.Files, filepath.Join(tree, wt.AgentFolder()), id)
			if err != nil {
				return "", ""
			}
			return file, rel
		}
	}
	return codexRolloutIn(a.Files, a.terminalCodexHome(), id)
}

func remEnvCodexRollout(ctx context.Context, api remenv.API, dir, id string) (bool, error) {
	mine := func(name string) bool {
		return strings.HasPrefix(name, "rollout-") && (strings.HasSuffix(name, "-"+id+".jsonl") || strings.Contains(name, "-"+id+"_") && strings.HasSuffix(name, ".jsonl"))
	}
	list := func(p string) ([]remenv.FileInfo, error) {
		l, err := api.ListDir(ctx, p)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return l, err
	}
	archived, err := list(path.Join(dir, "archived_sessions"))
	if err != nil {
		return false, err
	}
	for _, fi := range archived {
		if fi.Mode.IsRegular() && mine(fi.Name) {
			return true, nil
		}
	}
	var walk func(p string, depth int) (bool, error)
	walk = func(p string, depth int) (bool, error) {
		l, err := list(p)
		if err != nil {
			return false, err
		}
		for _, fi := range l {
			switch {
			case depth < 3 && fi.Mode.IsDir() && codexDatePart.MatchString(fi.Name):
				if found, err := walk(path.Join(p, fi.Name), depth+1); found || err != nil {
					return found, err
				}
			case depth == 3 && fi.Mode.IsRegular() && mine(fi.Name):
				return true, nil
			}
		}
		return false, nil
	}
	return walk(path.Join(dir, "sessions"), 0)
}

func codexForkMissingWords(session, place string) string {
	return "codex's conversation " + session + ", which this tab goes on with, has no rollout on this Mac, so it can't go on on " + place + "; bento starts no new one in its place"
}

func remEnvCodexTrusted(fsys files.FS, codexHome, main, remote string) string {
	if main == "" || remote == "" || codexHome == "" {
		return ""
	}
	b, err := fsys.ReadFile(filepath.Join(codexHome, "config.toml"))
	if err != nil || !agent.CodexTrusts(b, main) {
		return ""
	}
	return remote
}
