package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
)

func (a *App) startRemEnvOwnType(now time.Time, paneID core.ID, wt core.Worktree, p core.Pane, h core.RemEnv, remote string, kind core.AgentKind, argv []string, resume bool) {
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
	name := a.State.AgentTypeName(kind)
	if had == "" && len(argv) == 0 {
		a.remEnvRefused(now, paneID, fmt.Errorf("%s has no command to run on %s: give its type a command in Settings › Agents", name, h.Name), false)
		return
	}
	a.remEnvAttachAgain(now, paneID, p, had)
	_, ended := a.remEnvTask(now, paneID, wt, resume || had != "", a.remEnvStartCount(now, paneID, kind, had))
	spec := remenv.AgentSpec{Agent: remenv.AgentOwnType, Args: slices.Clone(argv), WorktreeDir: remote, Image: image.Tag(), Docker: h.Docker,
		ImageUser: remEnvAgentImageUser, Volume: wt.AgentFolder(), StartID: newStartID()}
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
	envIn := agentStartEnvIn{kind: sandbox.KindAgent, agent: kind, pane: paneID, session: p.SessionID, sb: sp.Sandbox,
		noTrack: a.State.Settings.AskNotToTrack}
	if acc, _, ok := a.State.AccountFor(paneID, kind); ok {
		envIn.gets = acc.AgentGets()
	}
	settings := a.startSettings(paneID)
	plain := had == ""
	var run *remEnvRun
	if plain {
		a.beginRemEnvStart(now, paneID, kind, &sp, resume)
		run = a.newRemEnvRun(paneID, h, sp.Name, wt.Branch, sandbox.KindAgent, resume)
	}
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
		if err := remEnvOwnKey(h, name, argv); err != nil {
			return "", err
		}
		run.enter(stepGit, wt.Branch)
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
				return had, nil
			}
			if run, err = a.remEnvStartAfresh(ctx, paneID, h, kind, &sp, wt.Branch); err != nil {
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
		}
		hello, err := api.Hello(ctx)
		if err != nil {
			return "", err
		}
		if !slices.Contains(hello.Capabilities, remenvapi.AgentsCommand) {
			return "", fmt.Errorf("%s on %s needs bento's server %s there.", name, h.Name, strconv.Itoa(remenvapi.OwnTypeSince))
		}
		if err := remEnvNetHeld(spec.Network, hello.Revision, h); err != nil {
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
		start := spec
		if len(sp.Sandbox.Toolchains) > 0 {
			run.enter(stepTools, "")
		}
		if start.ToolsLock, start.Tools, err = a.remEnvSpaceTools(ctx, api, h, sp, settings, spec.Image, spec.Docker, screen, true); err != nil {
			a.askRemEnvScripts(paneID, err, plain)
			return "", err
		}
		run.enter(stepVolumes, "")
		a.withSpaceEnv(hello.Capabilities, envIn, &start)
		run.enter(stepContainer, "")
		if _, err := a.startGateThere(ctx, paneID, core.StartedIn{StartPlace: sandbox.RemEnvPlace(sp.Sandbox)}); err != nil {
			return "", err
		}
		run.enter(core.StepContainerStarting, "")
		started := run.call("start", "starting the container")
		id, err := api.StartAgent(ctx, start)
		started(err)
		if err != nil {
			return "", err
		}
		a.noteStartedUnder(paneID, hello.VersionOf())
		fmt.Fprintf(screen, "Starting %s in a container on %s…\r\n", argv[0], h.Name)
		run.started()
		if plain {
			a.post(func() { a.claudeStarting(a.now(), paneID, resume, "") })
		}
		return id, nil
	}
	create = a.acrossDrops(paneID, h, nil, create)
	create = a.remEnvStartFails(paneID, a.remEnvCancellable(paneID, afterReplaced(before, h.Name, create)))
	program := name
	if len(argv) > 0 {
		program = argv[0]
	}
	s := a.serverTerminalStopping(paneID, h, a.paneGrid(paneID, had != ""), a.noteCancel(paneID, create), a.keepRemEnvPaneTerm(paneID, h), a.remEnvPaneLink(paneID), nil, ended, a.remEnvStartStops(paneID, h.Name, program, had != ""))
	if s == nil {
		return
	}
	sess := &session{term: s, started: now}
	a.attachRun(sess, paneID, kind)
	a.sessions.put(paneID, sess)
}
