package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/opencodebin"
)

const remEnvOpencodeUp = 3 * time.Minute

func remEnvOpencodeTooOld(ctx context.Context, api remenv.API, h core.RemEnv) error {
	if remEnvRevisionNow(ctx, api, h) >= core.RemEnvOpencodeSince {
		return nil
	}
	return &remenv.Failed{Sentence: fmt.Sprintf("OpenCode on %s needs bento's server %d there.", h.Name, core.RemEnvOpencodeSince)}
}

func (a *App) startRemEnvOpencode(now time.Time, paneID core.ID, wt core.Worktree, p core.Pane, h core.RemEnv, remote string, resume bool) {
	had := p.RemEnvTerm
	replaced, before := a.replaceRemEnvSession(paneID)
	if replaced {
		had, resume = "", true
	}
	sp, _, ok := a.worktreeOf(wt.ID)
	if !ok {
		a.remEnvRefused(now, paneID, errors.New("this worktree's space is no longer in bento, so its agent can't start"), false)
		return
	}
	a.remEnvAttachAgain(now, paneID, p, had)
	mode, ended := a.remEnvTask(now, paneID, wt, resume || had != "", a.remEnvStartCount(now, paneID, core.AgentOpencode, had))
	providers, first, missing := a.remEnvOpencodeProviders(paneID, h)
	ownKeys, lacking := a.remEnvOwnKeysReader(), a.remEnvOpencodeLacking(paneID)
	if len(lacking) == 0 {
		ownKeys = nil
	}
	signIn := h.OpencodeSignIn != ""
	if len(providers) == 0 && ownKeys == nil && !signIn {
		a.apply(now, core.SetPaneStart{PaneID: paneID, Error: missing[0]})
		ended("", accountCantBeUsed(errors.New(missing[0])))
		return
	}
	a.apply(now, core.SetPaneAccountRan{PaneID: paneID, ID: first.ID})
	var freshen []keyBinding
	for _, p := range core.Providers {
		if acc, _, ok := a.State.ProviderAccountFor(paneID, p); ok {
			freshen = append(freshen, a.startKeyBindings(h, acc)...)
		}
	}
	spec := remenv.AgentSpec{Agent: string(core.AgentOpencode), WorktreeDir: remote, Image: image.Tag(), Docker: h.Docker,
		ImageUser: remEnvAgentImageUser, Volume: wt.AgentFolder(), StartID: newStartID(), Providers: providers, OpencodePassword: newOpencodePassword(),
		OpencodeSignIn: a.State.Settings.OpencodeSignInBoxed}
	if signIn {
		spec.OpencodeAccount = remEnvOpencodeAccount
	}
	if spec.Docker == "" {
		spec.Docker = remenv.AnswerAccount
	}
	if repo, _, err := remEnvWorktreeDirs(h, macDirOf(a.State, wt.ID), wt.Branch); err == nil {
		spec.RepoDir = repo
	}
	spec.Git, spec.NoNetwork, spec.MemoryMB, spec.CPUs = remEnvSandbox(sp.Sandbox, h, spec.Docker)
	spec.Network = remEnvNetRule(sp.Sandbox)
	pkgs := remEnvPackages(sp.Sandbox.Packages)
	if len(pkgs) > 0 {
		spec.Image = image.PackagesTag(image.Tag(), pkgs)
	}
	tools := h.Tools && a.remEnvToolsOn(sp)
	a.setToolScope(paneID, a.remEnvToolScope(sp))
	receiver := a.hooks
	var tokens agent.Tokens
	if receiver != nil {
		tokens = receiver.Issue(paneID, tools)
	}
	toolsPort := remEnvToolsPort()
	var mcpIn *mcpStart
	if receiver != nil && h.Tools {
		st := a.remEnvMCPStart(paneID, sp, wt, toolsPort, h.MCP, core.AgentOpencode)
		mcpIn = &st
	}
	goesOn := resume || had != ""
	launch := agent.Launch{PaneID: paneID, SessionID: p.SessionID, Dir: remote, Model: a.opencodeStartModel(p.Model, goesOn), Effort: a.remEnvEffort(p, resume), FallbackModels: a.opencodeFallbackModels(paneID),
		SignInsFirst: a.opencodeSignInsFirst(paneID), Resume: goesOn, MustResume: a.mustResume(paneID, goesOn), AgentKind: core.AgentOpencode, PermissionMode: mode}
	if p.Fork != nil && !p.Saved && had == "" {
		launch.ForkFrom, launch.Resume, launch.MustResume = p.Fork.Session, false, false
		launch.Model = a.opencodeStartModel(p.Model, true)
	}
	launch.CarryIn = a.carriedFor(paneID, launch.ForkFrom)
	if words, kind := a.remEnvContained(paneID, resume); kind == launch.AgentKind {
		withWords := launch
		withWords.Command = words
		if agent.CanControlSession(withWords) {
			launch.Command = words
		}
	}
	kept := launch
	kept.Command, kept.NoAsking = startedWords(p, launch.AgentKind, launch.Command)
	at := sandbox.RemEnvPlace(sp.Sandbox)
	asking := launch.Command
	launch.Command, launch.NoAsking = agentWords(sp.Sandbox, at, launch.AgentKind, launch.Command, mode)
	envIn := agentStartEnvIn{kind: sandbox.KindAgent, agent: core.AgentOpencode, pane: paneID, session: p.SessionID, sb: sp.Sandbox,
		noTrack: a.State.Settings.AskNotToTrack}
	if acc, _, ok := a.State.AccountFor(paneID, core.AgentOpencode); ok {
		envIn.gets = acc.AgentGets()
	}
	if receiver != nil {
		launch.DecidePermission, kept.DecidePermission = receiver.DecidePermission, receiver.DecidePermission
		launch.Instructions = a.opencodeInstructions(paneID)
		kept.Instructions = launch.Instructions
	}
	link := a.RemEnvs.Link
	program := a.remEnvOpencodeProgram(h)
	settings := a.startSettings(paneID)
	plain := had == ""
	var run *remEnvRun
	if plain {
		a.beginRemEnvStart(now, paneID, core.AgentOpencode, &sp, resume)
		run = a.newRemEnvRun(paneID, h, sp.Name, wt.Branch, sandbox.KindAgent, resume)
	}
	var mine *session
	create := func(ctx context.Context, raw remenv.API, screen io.Writer, cols, rows int) (_ string, err error) {
		defer func() { run.failed(err) }()
		if had == "" {
			fresh, release, err := a.remEnvServerFirst(ctx, h, raw, a.startSays(paneID, run))
			if err != nil {
				return "", err
			}
			defer release()
			raw = fresh
			if err := remEnvOpencodeTooOld(ctx, raw, h); err != nil {
				return "", err
			}
		}
		api := run.api(raw)
		if plain {
			screen = startLog{a: a, pane: paneID}
		}
		run.enter(stepGit, wt.Branch)
		agentCfg, err := api.AgentConfig(ctx, spec.Volume)
		if err != nil {
			return "", err
		}
		a.post(func() {
			a.remEnvsState().agentCfg[paneID] = agentCfg
			if s, ok := a.sessions.lookup(paneID); ok {
				s.pasteMac, s.pasteInside = remenv.RemEnvPath(string(h.ID), path.Join(agentCfg, "bento-paste")), remenv.AgentPasteDir
			}
		})
		id, opens := "", launch
		if had != "" {
			runs, err := a.keptRuns(ctx, api, h, paneID, had, cols, rows)
			if err != nil {
				return "", err
			}
			if runs {
				id, opens = had, kept
			} else {
				if run, err = a.remEnvStartAfresh(ctx, paneID, h, core.AgentOpencode, &sp, wt.Branch); err != nil {
					return "", err
				}
				plain, resume = true, true
				fresh, release, err := a.remEnvServerFirst(ctx, h, raw, a.startSays(paneID, run))
				if err != nil {
					return "", err
				}
				defer release()
				raw = fresh
				if err := remEnvOpencodeTooOld(ctx, raw, h); err != nil {
					return "", err
				}
				api = run.api(raw)
				screen = startLog{a: a, pane: paneID}
				run.enter(stepGit, wt.Branch)
			}
		}
		if id == "" {
			if err := remEnvNetHeldNow(ctx, raw, spec.Network, h); err != nil {
				return "", err
			}
			var own []remenv.ProviderAccount
			if ownKeys != nil {
				var ownErr error
				if own, ownErr = a.remEnvOpencodeOwnKeys(ctx, api, h, ownKeys, lacking); ownErr != nil {
					if len(providers) == 0 {
						return "", ownErr
					}
					fmt.Fprintf(screen, "%s\r\n", ownErr)
				}
			}
			start := spec
			if signIn {
				hello, err := api.Hello(ctx)
				if err == nil {
					err = a.remEnvOpencodeReady(ctx, api, h, hello)
				}
				if err != nil {
					if len(providers)+len(own) == 0 {
						return "", err
					}
					start.OpencodeAccount = ""
					fmt.Fprintf(screen, "OpenCode Zen and Go don't run here this time: %s\r\n", err)
				}
			}
			if len(providers)+len(own) == 0 && start.OpencodeAccount == "" {
				return "", accountCantBeUsed(errors.New(missing[0]))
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
			start.Providers = remEnvProvidersIn(start.Providers, own)
			missing = remEnvMissingLeft(h, missing, own)
			if len(sp.Sandbox.Toolchains) > 0 {
				run.enter(stepTools, "")
			}
			if start.ToolsLock, start.Tools, err = a.remEnvSpaceTools(ctx, api, h, sp, settings, spec.Image, spec.Docker, screen, true); err != nil {
				a.askRemEnvScripts(paneID, err, plain)
				return "", err
			}
			run.enter(stepOpencode, "")
			prog, err := program(withBoard(ctx, run.boardOf()), screen)
			if err != nil {
				return "", err
			}
			run.enter(stepVolumes, "")
			if start.OpencodeConfig, start.ToolsPort, err = a.remEnvOpencodeConfig(toolsPort, tools, mcpIn, sp.Sandbox); err != nil {
				return "", err
			}
			start.OpencodeVersion, start.OpencodeSHA256 = prog.version, prog.sum
			start.Cols, start.Rows = cols, rows
			hello, err := remEnvStartHello(ctx, api, h)
			if err != nil {
				return "", err
			}
			a.withSpaceEnv(hello.Capabilities, envIn, &start)
			run.enter(stepContainer, "")
			if err := a.freshenRemEnvKeys(ctx, api, h, freshen); err != nil {
				return "", err
			}
			asks, err := a.startGateThere(ctx, paneID, core.StartedIn{StartPlace: at, NoAsking: launch.NoAsking})
			if err != nil {
				return "", err
			}
			if asks {
				opens.Command, opens.NoAsking = asking, false
			}
			run.enter(core.StepContainerStarting, "")
			started := run.call("start", "starting the container")
			id, err = api.StartAgent(ctx, start)
			started(err)
			if errors.Is(err, remenv.ErrNoOpencode) {
				if err := prog.send(ctx, run, link, h, screen); err != nil {
					return "", err
				}
				id, err = api.StartAgent(ctx, start)
			}
			if err != nil {
				return "", err
			}
			a.noteStartedUnder(paneID, h.ServerVersion())
			fmt.Fprintf(screen, "Starting OpenCode in a container on %s…\r\n", h.Name)
			run.started()
			if plain {
				a.post(func() { a.claudeStarting(a.now(), paneID, resume, "") })
			}
			for _, why := range missing {
				fmt.Fprintf(screen, "%s\r\n", why)
			}
		}
		a.attachRemEnvHooks(h, paneID, id, receiver, tokens)
		if tools || mcpIn != nil {
			a.attachRemEnvTools(h, paneID, id, receiver, tokens)
		}
		a.post(func() {
			sess := mine
			a.background(func() {
				a.startRemEnvOpencodeControl(h, paneID, id, opens, spec.OpencodePassword, remote, sess, ended)
			})
		})
		return id, nil
	}
	failed := func(id string, err error) {
		if err != nil {
			ended(id, err)
		}
	}
	create = a.acrossDrops(paneID, h, nil, create)
	create = a.remEnvStartFails(paneID, a.remEnvCancellable(paneID, afterReplaced(before, h.Name, create)))
	s := a.serverTerminalStopping(paneID, h, a.paneGrid(paneID, had != ""), create, a.keepRemEnvPaneTerm(paneID, h), a.remEnvPaneLink(paneID), nil, failed, a.remEnvStartStops(paneID, h.Name, "opencode", had != ""))
	if s == nil {
		return
	}
	sess := &session{term: s, started: now, agent: true}
	a.attachRun(sess, paneID, core.AgentOpencode)
	a.sessions.put(paneID, sess)
	mine = sess
}

func (a *App) startRemEnvOpencodeControl(h core.RemEnv, paneID core.ID, id string, l agent.Launch, password, worktree string, sess *session, ended func(id string, err error)) {
	link := a.RemEnvs.Link
	hooks := a.hooks
	ctx, cancel := context.WithTimeout(context.Background(), remEnvOpencodeUp)
	defer cancel()
	if !a.holdRemEnvStream(h.ID, paneID, "control", cancel) {
		ended("", errStartCancelled)
		return
	}
	var containerEnded <-chan struct{}
	if sess != nil {
		containerEnded = sess.programDone()
	}
	srv, err := agent.StartRemoteOpencode(ctx, l, agent.OpencodeRemote{
		Dial: func(ctx context.Context) (io.ReadWriteCloser, error) {
			return link.AttachControl(remenv.Quietly(ctx), h.Name, h.Target, h.Revision, id)
		},
		Password:   password,
		FromRemEnv: func(ev agent.Event) agent.Event { return remEnvOpencodeEvent(ev, worktree) },
		Up:         remEnvOpencodeUp,
		Ended:      containerEnded,
		Asked:      func(x agent.OpencodeAsk) { a.postOpencodeAsk(paneID, x) },
		Replied:    func(id string) { a.endOpencodeAsk(paneID, id) },
	}, func(ev agent.Event) {
		if hooks == nil || ev.Hook == agent.HookSessionControl {
			if a.OnOutput != nil {
				a.OnOutput()
			}
			return
		}
		ev.PaneID = paneID
		if st := eventState(ev.Hook); st != "" {
			a.remEnvStateBox(paneID).Set(st)
		}
		if ev.Hook == agent.HookStop {
			a.post(func() { a.keepRemEnvOpencodeConversation(h, paneID, sess) })
		}
		hooks.Publish(ev)
	})
	if err == nil {
		stop := func() { crash.Go("closing OpenCode's server there", func() { _ = srv.Close() }) }
		if ctx.Err() != nil || !a.holdRemEnvStream(h.ID, paneID, "control", stop) {
			_ = srv.Close()
		}
	}
	a.post(func() {
		if sess == nil || a.sessions.get(paneID) != sess {
			if srv != nil {
				a.background(func() { _ = srv.Close() })
			}
			ended("", errStartCancelled)
			return
		}
		if errors.Is(err, agent.ErrConversationGone) {
			a.apply(a.now(), conversationGone(paneID, core.AgentOpencode, "isn't where "+core.AgentOpencode.Display()+" keeps it on "+h.Name+" any more, so it can't be resumed there; bento starts no new one in its place"))
			ended("", err)
			return
		}
		if err != nil {
			err = a.opencodeStartFailed(sess, err)
			gone := false
			select {
			case <-containerEnded:
				gone = true
			default:
			}
			if gone {
				a.remEnvStartStopped(a.now(), paneID, remEnvOpencodeStopped(err, sess.screen()))
			} else {
				a.apply(a.now(), startFailedKeeping(paneID, err))
			}
			ended("", err)
			return
		}
		ended(id, nil)
		sess.codex, sess.control = srv, srv
		interruptThroughController(sess)
		snap := srv.Snapshot()
		if core.PlainSessionID(snap.ThreadID) {
			a.apply(a.now(), core.SetPaneSession{PaneID: paneID, SessionID: snap.ThreadID})
		}
		a.claudeStarting(a.now(), paneID, l.Resume, snap.ThreadID)
		if hooks != nil {
			hooks.Publish(agent.Event{PaneID: paneID, Hook: agent.HookSessionStart, SessionID: snap.ThreadID, Agent: core.AgentOpencode})
		}
	})
}

func remEnvOpencodeStopped(err error, screen string) error {
	words := err.Error()
	f := remenv.FailedOfWords(words)
	f.Output, f.Err = remenv.KeptOutput(screen), err
	return f
}

func (a *App) remEnvOpencodeProviders(paneID core.ID, h core.RemEnv) (out []remenv.ProviderAccount, first core.Account, missing []string) {
	for _, p := range core.Providers {
		acc, _, ok := a.State.ProviderAccountFor(paneID, p)
		if why := core.RemEnvProviderMissing(h, p, acc, ok); why != "" {
			missing = append(missing, why)
			continue
		}
		held, _ := a.remEnvAccountOf(h, acc)
		if held == nil {
			continue
		}
		name := remenv.ProviderAnthropic
		if p == core.ProviderOpenAI {
			name = remenv.ProviderResponses
		}
		if first.ID == "" {
			first = acc
		}
		out = append(out, remenv.ProviderAccount{Provider: name, Account: held, Models: opencodeGatewayNames(acc)})
	}
	return out, first, missing
}

func (a *App) remEnvOpencodeConfig(port uint32, tools bool, in *mcpStart, sb core.Sandbox) (string, uint32, error) {
	url := remEnvToolsBase(port) + agent.RemEnvToolsPath
	cfg, toolsURL := "", ""
	if tools {
		cfg, toolsURL = concierge.Config(url), url
	}
	var ask, deny []string
	var repo mcp.Answers
	if in != nil {
		out := a.planMCP(*in)
		cfg = withServers(cfg, out.servers)
		ask, deny = out.ask, out.deny
		repo = a.spaceRepoAnswers(*in)
	}
	c := ""
	if cfg != "" {
		var err error
		if c, err = agent.OpencodeHostConfig(cfg, toolsURL, ask, deny, repo); err != nil {
			return "", 0, err
		}
	} else {
		port = 0
	}
	return withMacOpencodeSettings(c, remEnvOpencodeSettings(a.Files, sb)), port, nil
}

var remEnvOpencodeKeep = []string{"providers", "provider", "enabled_providers", "disabled_providers", "model", "small_model", "mcp"}

const maxRemEnvOpencodeConfig = 256 << 10

func remEnvOpencodeSettings(fsys files.FS, sb core.Sandbox) map[string]any {
	file := agent.OpencodeConfigFile(fsys)
	if file == "" {
		return nil
	}
	_, keyless, err := opencodeBoxSettings(fsys, filepath.Dir(file), sb.Home, sb.Skills)
	if err != nil || len(keyless) == 0 {
		return nil
	}
	var cfg map[string]any
	if json.Unmarshal(keyless, &cfg) != nil {
		return nil
	}
	for _, k := range remEnvOpencodeKeep {
		delete(cfg, k)
	}
	if len(cfg) == 0 {
		return nil
	}
	return cfg
}

func withMacOpencodeSettings(c string, mac map[string]any) string {
	if len(mac) == 0 {
		return c
	}
	if c != "" {
		var own map[string]any
		if json.Unmarshal([]byte(c), &own) != nil {
			return c
		}
		mergeOver(mac, own)
	}
	b, err := json.Marshal(mac)
	if err != nil || len(b) > maxRemEnvOpencodeConfig {
		slog.Warn("this Mac's OpenCode settings left out of a remote start", "bytes", len(b), "err", err)
		return c
	}
	return string(b)
}

func mergeOver(into, over map[string]any) {
	for k, v := range over {
		if sub, ok := v.(map[string]any); ok {
			if have, ok := into[k].(map[string]any); ok {
				mergeOver(have, sub)
				continue
			}
		}
		into[k] = v
	}
}

func newOpencodePassword() string {
	return newStartID() + newStartID()
}

type opencodeProgram struct {
	version, sum, file string
	size               int64
	a                  *App
}

func (a *App) remEnvOpencodeProgram(h core.RemEnv) func(ctx context.Context, screen io.Writer) (opencodeProgram, error) {
	return func(ctx context.Context, screen io.Writer) (opencodeProgram, error) {
		version, err := a.opencodeVersion(ctx)
		if err != nil {
			return opencodeProgram{}, err
		}
		platform, err := opencodebin.Platform(h.Facts.Arch)
		if err != nil {
			return opencodeProgram{}, err
		}
		store := a.opencodeStore()
		if _, err := a.Files.Stat(store.Path(version, platform)); err != nil {
			fmt.Fprintf(screen, "Downloading OpenCode %s for Linux to this Mac from its release on GitHub (github.com/anomalyco/opencode), kept only if it has the SHA-256 the release names…\r\n", version)
		}
		dl := &downloadLine{board: boardIn(ctx), what: "This Mac is downloading OpenCode " + version + " for Linux"}
		defer dl.close()
		file, err := once(&a.sbx.flight, "opencode:"+version+":"+platform, func() (string, error) {
			return store.Ensure(ctx, version, platform, dl.count)
		})
		if err != nil {
			return opencodeProgram{}, err
		}
		st, err := a.Files.Stat(file)
		if err != nil {
			return opencodeProgram{}, err
		}
		sum, err := a.fileSHA256(file)
		if err != nil {
			return opencodeProgram{}, err
		}
		return opencodeProgram{version: version, sum: sum, file: file, size: st.Size(), a: a}, nil
	}
}

func (p opencodeProgram) send(ctx context.Context, run *remEnvRun, link remenv.Link, h core.RemEnv, screen io.Writer) error {
	fmt.Fprintf(screen, "Sending OpenCode %s (%s, from its release on GitHub, SHA-256 %s…) to %s, into ~/%s; checked there before it is kept…\r\n",
		p.version, remenv.MB(p.size), p.sum[:12], h.Name, path.Dir(remenv.OpencodePath(p.version)))
	l := run.sending("OpenCode", p.version)
	defer l.close()
	return run.sendRetrying(ctx, l, func() error {
		f, err := p.a.Files.Open(p.file)
		if err != nil {
			return err
		}
		defer f.Close()
		return link.PutOpencode(ctx, h.Name, h.Target, p.version, f, p.size, p.sum, sent(l))
	})
}

const (
	remEnvEventText  = 64 << 10
	remEnvEventWord  = 4 << 10
	remEnvEventLines = 2000
)

var remEnvOpencodeSession = regexp.MustCompile(`^ses_[A-Za-z0-9]{1,64}$`)

func remEnvOpencodeEvent(ev agent.Event, worktree string) agent.Event {
	text := func(s string) string { return remenv.RemEnvWords(s, remEnvEventText, remEnvEventLines) }
	word := func(s string) string { return remenv.RemEnvWords(s, remEnvEventWord, 1) }
	ev.Prompt, ev.Reply, ev.Plan, ev.ToolOutput, ev.Message = text(ev.Prompt), text(ev.Reply), text(ev.Plan), text(ev.ToolOutput), text(ev.Message)
	ev.Notification, ev.Reason, ev.ToolCommand, ev.ToolDescription = text(ev.Notification), text(ev.Reason), text(ev.ToolCommand), text(ev.ToolDescription)
	ev.ToolName, ev.SessionName, ev.Model, ev.AgentID = word(ev.ToolName), word(ev.SessionName), word(ev.Model), word(ev.AgentID)
	for i := range ev.Questions {
		ev.Questions[i] = text(ev.Questions[i])
	}
	for i := range ev.Running {
		ev.Running[i] = word(ev.Running[i])
	}
	ev.ToolPath = insideRemEnvWorktree(ev.ToolPath, worktree)
	ev.Cwd = insideRemEnvWorktree(ev.Cwd, worktree)
	if ev.SessionID != "" && !remEnvOpencodeSession.MatchString(ev.SessionID) {
		ev.SessionID = ""
	}
	ev.Limits = nil
	return ev
}

func insideRemEnvWorktree(p, worktree string) string {
	if p == "" || worktree == "" || !path.IsAbs(p) {
		return ""
	}
	c := path.Clean(p)
	if c == worktree || strings.HasPrefix(c, strings.TrimSuffix(worktree, "/")+"/") {
		return c
	}
	return ""
}

func (a *App) keepRemEnvOpencodeConversation(h core.RemEnv, paneID core.ID, sess *session) {
	if a.RemEnvConversationsDir == "" || sess == nil || a.sessions.get(paneID) != sess || sess.exporting {
		return
	}
	exp, ok := sess.codex.(agent.ConversationExporter)
	if !ok {
		return
	}
	sess.exporting = true
	dir := filepath.Join(a.RemEnvConversationsDir, string(h.ID))
	mirror, mirrorDir := a.MirrorConversation, ""
	if mirror != nil {
		mirrorDir, _ = a.mirrorDir(paneID)
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		data, err := exp.ExportConversation(ctx)
		if err == nil {
			err = a.keepRemEnvExport(dir, data)
		}
		mirrored := false
		if err == nil && mirrorDir != "" {
			if _, merr := mirror(ctx, a.opencodeMacLaunch(), data, mirrorDir); merr != nil {
				slog.Info("mirroring a conversation on this Mac", "pane", paneID, "err", merr)
			} else {
				mirrored = true
			}
		}
		a.post(func() {
			sess.exporting = false
			if err != nil {
				slog.Warn("keeping OpenCode's conversation from a remote environment", "pane", paneID, "host", h.ID, "err", err)
			}
			if mirrored {
				if a.mirror.sent == nil {
					a.mirror.sent = map[core.ID][32]byte{}
				}
				a.mirror.sent[paneID] = sha256.Sum256(data)
			}
		})
	})
}

func (a *App) keepRemEnvExport(dir string, data []byte) error {
	var exp struct {
		Info struct {
			ID string `json:"id"`
		} `json:"info"`
	}
	if !json.Valid(data) || json.Unmarshal(data, &exp) != nil || !remEnvOpencodeSession.MatchString(exp.Info.ID) {
		return errors.New("the remote environment's export isn't an OpenCode conversation")
	}
	if err := a.Files.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	to := filepath.Join(dir, exp.Info.ID+".json")
	var total int64
	files, had := 0, int64(-1)
	if es, err := a.Files.ReadDir(dir); err == nil {
		for _, e := range es {
			info, err := e.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			if e.Name() == filepath.Base(to) {
				had = info.Size()
				continue
			}
			total += info.Size()
			files++
		}
	}
	if st, err := a.Files.Lstat(to); err == nil && !st.Mode().IsRegular() {
		return errors.New("never through a link")
	}
	if had < 0 && files >= maxCopiedFiles || total+int64(len(data)) > maxCopiedTotal {
		why := whyOverTotal()
		if had < 0 && files >= maxCopiedFiles {
			why = whyOverCount()
		}
		return copyCapped{words: "stopped at what this Mac keeps of a remote environment's conversations", why: why}
	}
	tmp, err := a.Files.CreateTemp(dir, ".export-*")
	if err != nil {
		return err
	}
	defer a.Files.Remove(tmp.Name())
	_, werr := tmp.Write(data)
	if err := errors.Join(werr, tmp.Close()); err != nil {
		return err
	}
	return a.Files.Rename(tmp.Name(), to)
}

func (a *App) remEnvStateBox(paneID core.ID) *remenv.StateBox {
	st := a.remEnvsState()
	st.statesMu.Lock()
	defer st.statesMu.Unlock()
	if st.states == nil {
		st.states = map[core.ID]*remenv.StateBox{}
	}
	if st.states[paneID] == nil {
		st.states[paneID] = &remenv.StateBox{}
	}
	return st.states[paneID]
}

func eventState(hook string) string {
	switch hook {
	case agent.HookUserPromptSubmit, agent.HookPreToolUse, agent.HookPostToolUse:
		return remenv.AgentWorking
	case agent.HookPermissionRequest:
		return remenv.AgentAsking
	case agent.HookStop:
		return remenv.AgentIdle
	}
	return ""
}

func stateHook(state string) string {
	switch state {
	case remenv.AgentWorking:
		return agent.HookUserPromptSubmit
	case remenv.AgentAsking:
		return agent.HookPermissionRequest
	}
	return agent.HookStop
}

func (a *App) postOpencodeAsk(paneID core.ID, x agent.OpencodeAsk) {
	box := a.ownAsksBox(paneID)
	o := &a.remEnvsState().ownAsks
	o.mu.Lock()
	p := o.panes[paneID]
	if p.opencode == nil {
		p.opencode, p.opencodeOf = map[uint64]agent.OpencodeAsk{}, map[string]uint64{}
	}
	if _, posted := p.opencodeOf[x.ID]; posted {
		o.mu.Unlock()
		return
	}
	id := rand.Uint64() | 1
	p.opencode[id], p.opencodeOf[x.ID] = x, id
	o.mu.Unlock()
	what := x.Event.ToolCommand
	if what == "" {
		what = x.Event.ToolPath
	}
	box.Post(remenv.OwnAsk{ID: id, Kind: remenv.AskOpencode, Server: "opencode", Tool: cmpOr(x.Event.ToolName, "permission"), Args: what, Why: x.Event.ToolDescription})
}

func (a *App) endOpencodeAsk(paneID core.ID, request string) {
	box := a.ownAsksBox(paneID)
	o := &a.remEnvsState().ownAsks
	o.mu.Lock()
	p := o.panes[paneID]
	id, ok := p.opencodeOf[request]
	if ok {
		delete(p.opencodeOf, request)
		delete(p.opencode, id)
	}
	o.mu.Unlock()
	if ok {
		box.End(id, remenv.AskEnded)
	}
}

func (a *App) opencodeAskAnswered(paneID core.ID, id uint64, byName string, allow bool) bool {
	o := &a.remEnvsState().ownAsks
	o.mu.Lock()
	p := o.panes[paneID]
	var x agent.OpencodeAsk
	ok := false
	if p != nil && p.opencode != nil {
		x, ok = p.opencode[id]
	}
	o.mu.Unlock()
	if !ok {
		return false
	}
	if !remenv.MayAnswer(remenv.AskOpencode) {
		return true
	}
	s := a.sessions.get(paneID)
	srv, isOC := sessCodex(s).(*agent.OpencodeServer)
	if !isOC {
		return true
	}
	box := a.ownAsksBox(paneID)
	out, words := remenv.AskAllowed, byName+" allowed it"
	if !allow {
		out, words = remenv.AskDenied, byName+" denied it"
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if srv.ReplyPermission(ctx, x.Session, x.ID, allow) != nil {
			return
		}
		o.mu.Lock()
		if p := o.panes[paneID]; p != nil {
			delete(p.opencodeOf, x.ID)
			delete(p.opencode, id)
		}
		o.mu.Unlock()
		box.End(id, out)
		a.post(func() { a.setRemEnvAnswered(paneID, words) })
	})
	return true
}

func sessCodex(s *session) agent.CodexController {
	if s == nil {
		return nil
	}
	return s.codex
}
