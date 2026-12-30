package app

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/claudebin"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func remEnvWorktreeDirs(h core.RemEnv, mainDir, branch string) (repo, wt string, err error) {
	name := worktree.Sanitize(branch)
	if name == "" {
		return "", "", fmt.Errorf("branch %q has no letters to name a folder with", branch)
	}
	repo = remEnvCloneDir(h, mainDir)
	return repo, repo + "." + name, nil
}

func remEnvCloneDir(h core.RemEnv, mainDir string) string {
	dir := h.Choice.SandboxDir
	if dir == "" {
		dir = remenv.DefaultSandboxDir
	}
	return path.Join(dir, filepath.Base(mainDir))
}

func remEnvAbs(h core.RemEnv, dir string) string {
	if rest, ok := strings.CutPrefix(dir, "~/"); ok {
		return path.Join(h.Facts.Home, rest)
	}
	return path.Clean(dir)
}

func originForRemEnv(origin string) string {
	if strings.HasPrefix(origin, "/") || strings.HasPrefix(origin, "file:") || strings.HasPrefix(origin, "~") {
		return ""
	}
	return origin
}

func (a *App) originOf(dir string) (string, error) {
	origin, err := a.remoteURLOf(dir, "origin")
	if errors.Is(err, git.ErrNotFound) {
		return "", nil
	}
	return origin, err
}

func (a *App) createOnRemEnv(ctx context.Context, run *createRun) {
	h, ok := a.State.RemEnv(run.remEnv)
	link := a.RemEnvs.Link
	var clone, place string
	var existing bool
	end := func(res worktree.CreateResult) {
		a.post(func() {
			if run.cancel != nil {
				run.cancel()
			}
			run.cancel, run.madeIn, run.existing, run.place = nil, clone, existing, place
			a.createEnded(a.now(), run, res)
		})
	}
	var fail func(err error)
	failAs := func(step string, err error) {
		run.mu.Lock()
		run.failedAs = step
		run.mu.Unlock()
		fail(err)
	}
	fail = func(err error) {
		stop := worktree.StopOther
		if ctx.Err() != nil {
			stop = worktree.StopCancelled
		}
		run.mu.Lock()
		run.output.WriteString(err.Error() + "\n")
		run.mu.Unlock()
		end(worktree.CreateResult{Err: err, Stop: stop, Output: err.Error()})
	}
	noCommits := func() {
		why := core.NoCommitsToSend(run.spaceName, h.Name)
		run.mu.Lock()
		run.failedAs, run.failedWhy = "Nothing to start from in "+run.spaceName, why
		run.mu.Unlock()
		end(worktree.CreateResult{Err: errors.New(why), Stop: worktree.StopOther})
	}
	if !ok || link == nil {
		fail(errors.New("the remote environment is no longer in bento"))
		return
	}
	dir, branch, base, settings := run.dir, run.branch, run.base, run.settings
	in := a.remEnvStartInOf(run)
	held, hold := run.held, createHold(run.branch, run.heldOn)
	a.background(func() {
		defer held.panics()
		held.join(hold)
		origin, err := a.originOf(dir)
		if err != nil {
			failAs("Could not read "+run.spaceName+"'s git config", fmt.Errorf("bento couldn't read %s's git config on this Mac: %w", run.spaceName, err))
			return
		}
		origin = originForRemEnv(origin)
		send := origin == ""
		if send && worktree.NoCommits(a.gitAt(dir)) {
			noCommits()
			return
		}
		repo, wt, err := remEnvWorktreeDirs(h, dir, branch)
		if err != nil {
			fail(err)
			return
		}
		api, hello, release, err := a.remEnvAPIFresh(ctx, h)
		if err != nil {
			fail(remEnvServerSilent(h.Name, err))
			return
		}
		defer release()
		if why, lacks := remenvapi.Lacks(hello.Capabilities, remenvv1.Git_AddWorktree_FullMethodName, h.Name); lacks {
			fail(errors.New("a worktree there " + why))
			return
		}
		if send && hello.Revision < remenvapi.NoOriginSince {
			run.mu.Lock()
			run.updateOn = h.ID
			run.mu.Unlock()
			failAs(fmt.Sprintf("bento's server on %s is too old for %s", h.Name, run.spaceName),
				fmt.Errorf("%s has no remote, and bento's server on %s is too old to take it from this Mac: update it, then try again", run.spaceName, h.Name))
			return
		}
		spec := remenv.WorktreeSpec{Origin: origin, RepoDir: repo, WorktreeDir: wt, Branch: branch, Base: base}
		told := func(p remenv.Progress) {
			a.createTold(run, func(at time.Time) {
				line := remenv.Line(p.Text, remenv.MaxDetail)
				run.output.WriteString(line + "\n")
				for i := range run.steps {
					if s := &run.steps[i]; s.State == core.StepNow {
						s.Line, s.Spoke = line, at
					}
				}
			})
		}
		_, lacksFrom := remenvapi.Lacks(hello.Capabilities, remenvv1.Git_AddWorktreeFrom_FullMethodName, h.Name)
		in.from = !lacksFrom
		if (in.pr > 0 || in.asIs || in.parent.ID != "") && lacksFrom {
			why, _ := remenvapi.Lacks(hello.Capabilities, remenvv1.Git_AddWorktreeFrom_FullMethodName, h.Name)
			fail(errors.New("a worktree there from " + startWords(in) + " " + why))
			return
		}
		if run.fromDefault && send {
			branch := worktree.DefaultBranch(a.gitAt(dir))
			spec.Base = branch
			a.createTold(run, func(at time.Time) {
				run.defaultBranch, run.local, run.startAt = branch, "the space has no remote", branch
				run.copying(at)
			})
		}
		if run.fromDefault && !send {
			branch, lead := a.remEnvDefaultBase(ctx, dir)
			if !in.from {
				lead = gitdiff.LocalBase{}
			}
			if lead.Own > 0 {
				in.base, spec.Base = branch, branch
			}
			a.createTold(run, func(at time.Time) {
				run.defaultBranch, run.lead, run.startAt = branch, lead, cmp.Or(in.base, "origin/"+branch)
				run.begin(core.CreateStepAdd, at)
			})
		}
		start, err := a.remEnvStartOf(ctx, in)
		if err != nil {
			fail(err)
			return
		}
		if in.pr > 0 {
			a.createTold(run, func(at time.Time) { run.begin(core.CreateStepAdd, at) })
		}
		if start != nil {
			defer a.dropMacRef(dir, start.drop)
			spec.Start, spec.Existing = start.oid, start.existing
		}
		if !spec.Existing && a.branchThere(remenv.RemEnvPath(string(h.ID), remEnvAbs(h, repo)), branch) {
			if why := branchThereRefused(run, true); why != "" {
				fail(errors.New(why))
				return
			}
			spec.Existing = true
			if run.startFrom != "" {
				start, spec.Start = nil, ""
			}
		}
		unseen := false
		if run.moves {
			at := remenv.RemEnvPath(string(h.ID), remEnvAbs(h, wt))
			var path string
			var res worktree.CreateResult
			var ended bool
			path, unseen, res, ended = a.movePlaceAt(ctx, remenv.RemEnvPath(string(h.ID), remEnvAbs(h, repo)), at, branch, h.Name, remEnvForm(h.ID))
			if ended {
				clone, existing = remenv.RemEnvPath(string(h.ID), remEnvAbs(h, repo)), true
				end(res)
				return
			}
			if path != "" {
				wt = core.PlacePath(path)
				spec.WorktreeDir = wt
			}
		}
		add := func(whole bool) error {
			if start != nil && !(send && strings.HasPrefix(start.ref, "refs/heads/")) {
				var err error
				if spec.StartSeed, err = a.sendStart(ctx, api, dir, h.Name, start, whole, told); err != nil {
					return err
				}
			}
			var err error
			a.changeCheckout([]string{remenv.RemEnvPath(string(h.ID), remEnvAbs(h, wt))}, func() { err = api.AddWorktree(ctx, spec, told) })
			return err
		}
		attempt := func() error {
			if send {
				a.createTold(run, run.copying)
				var err error
				if spec.Seed, err = a.seedNoOrigin(ctx, api, h, dir, remenv.RemEnvPath(string(h.ID), remEnvAbs(h, repo)), told); err != nil {
					return err
				}
				a.createTold(run, func(at time.Time) { run.begin(core.CreateStepAdd, at) })
			}
			err := add(false)
			if err != nil && !send && unreachedRemote(err.Error()) {
				if spec.Base == "" {
					spec.Base = worktree.DefaultBranch(a.gitAt(dir))
				}
				a.createTold(run, run.copying)
				if spec.Seed, err = a.seedRemEnv(ctx, api, dir, h.Name, origin, spec.Base, told); err == nil {
					a.createTold(run, func(at time.Time) { run.begin(core.CreateStepAdd, at) })
					err = add(false)
				}
			}
			if lacksStartBase(err) {
				err = add(true)
			}
			return err
		}
		asked := wt
		repoThere := remenv.RemEnvPath(string(h.ID), remEnvAbs(h, repo))
		absent := unseen && a.branchSurelyAbsent(ctx, repoThere, branch)
		left := false
		clone, existing = repoThere, spec.Existing
		if at := remenv.RemEnvPath(string(h.ID), remEnvAbs(h, wt)); a.freeAt(at) {
			place = at
		}
		err = attempt()
		for n := 2; unseen && gitWontWriteOver(err, wt); n++ {
			if a.madeForNothing(ctx, repoThere, spec, absent) {
				_ = a.gitAt(repoThere).DeleteBranch(ctx, branch)
			} else {
				left = true
			}
			if n > 9 {
				break
			}
			wt = asked + "-" + strconv.Itoa(n)
			spec.WorktreeDir = wt
			place = ""
			if at := remenv.RemEnvPath(string(h.ID), remEnvAbs(h, wt)); a.freeAt(at) {
				place = at
			}
			err = attempt()
		}
		if err != nil && a.originIsEmpty(run, dir) {
			noCommits()
			return
		}
		if err != nil {
			why := remenv.FolderTrouble(remEnvWorktreeFailed(wt, h.Name, err), h.Choice.DirOf(), h.Name)
			if left {
				why += " " + branchLeftWords(branch, h.Name)
			}
			fail(errors.New(why))
			return
		}
		if wt != asked {
			made := remenv.RemEnvPath(string(h.ID), remEnvAbs(h, wt))
			why := madeBesideWords(remenv.RemEnvPath(string(h.ID), remEnvAbs(h, asked)), made, h.Name)
			a.post(func() {
				if a.madeBeside == nil {
					a.madeBeside = map[string]string{}
				}
				a.madeBeside[filepath.Clean(core.PlacePath(made))] = why
			})
		}
		run.sentFromMac = spec.Seed != ""
		clone, existing = remenv.RemEnvPath(string(h.ID), remEnvAbs(h, repo)), spec.Existing
		made := remenv.RemEnvPath(string(h.ID), remEnvAbs(h, wt))
		end(a.Worktrees.RunOnCreate(ctx, clone, made, worktree.CreateOptions{Branch: branch, Settings: settings}, a.createWatch(run)))
	})
}

func (a *App) originIsEmpty(run *createRun, dir string) bool {
	run.mu.Lock()
	unborn := strings.Contains(run.output.String(), "fatal: invalid reference: ")
	run.mu.Unlock()
	return unborn && worktree.NoCommits(a.gitAt(dir))
}

func (a *App) remEnvDefaultBase(ctx context.Context, dir string) (string, gitdiff.LocalBase) {
	r := a.gitAt(dir)
	branch := worktree.DefaultBranch(r)
	limited, stop := context.WithTimeout(ctx, startFetchFor)
	_ = gitdiff.FetchBranch(limited, r, gitdiff.Origin(branch))
	stop()
	lead, _ := gitdiff.ReadLocalBase(ctx, r, branch)
	return branch, lead
}

func (a *App) remEnvStartable(wt core.Worktree) (h core.RemEnv, remote, why string) {
	h, ok := a.State.RemEnv(wt.RemEnv)
	switch {
	case !ok:
		return h, "", "the remote environment this worktree is on is no longer in bento (Settings › Remote Environments), so its agent can't start"
	case a.RemEnvs.Link == nil:
		return h, "", "this bento can't reach remote environments, so an agent on " + h.Name + " can't start"
	}
	_, remote, ok = remenv.SplitRemEnvPath(wt.Path)
	if !ok {
		return h, "", "bento can't read this worktree's folder on " + h.Name + " (" + wt.Path + "), so its agent can't start"
	}
	return h, remote, ""
}

func (a *App) remEnvRefused(now time.Time, paneID core.ID, err error, said bool) {
	a.nextStopGen(paneID)
	if !said {
		a.apply(now, core.SetPaneStart{PaneID: paneID, Error: err.Error(), At: now})
	}
	actor, restart := a.takeStartAsk(paneID)
	a.countStartFailed(actor, restart, err, 2)
}

func (a *App) acrossDrops(paneID core.ID, h core.RemEnv, made *startMade, create func(ctx context.Context, api remenv.API, tty io.Writer, cols, rows int) (string, error)) func(ctx context.Context, api remenv.API, tty io.Writer, cols, rows int) (string, error) {
	return func(ctx context.Context, api remenv.API, tty io.Writer, cols, rows int) (string, error) {
		id, err := a.startRetrying(paneID, h, func(ctx context.Context, api remenv.API) (string, error) {
			return create(ctx, api, tty, cols, rows)
		})(ctx, api)
		var cs *cancelledStart
		if errors.Is(err, errStartCancelled) && !errors.As(err, &cs) {
			err = a.undoStartOn(h, made)
		}
		return id, err
	}
}

const remEnvAgentImageUser = "1000:1000"

func (a *App) startRemEnvAgent(now time.Time, paneID core.ID, wt core.Worktree, p core.Pane, h core.RemEnv, remote string, kind core.AgentKind, own []string, resume bool) {
	macFork := ""
	if kind != core.AgentCodex && remEnvForksFromMac(p, wt) {
		file, known := a.remEnvForkFile(paneID, p.Fork.Session, resume)
		if !known {
			return
		}
		macFork = file
	}
	had := p.RemEnvTerm
	replaced, before := a.replaceRemEnvSession(paneID)
	if replaced {
		had, resume = "", true
	}
	a.remEnvAttachAgain(now, paneID, p, had)
	mode, ended := a.remEnvTask(now, paneID, wt, resume || had != "", a.remEnvStartCount(now, paneID, kind, had))
	started := core.StartedIn{StartPlace: sandbox.RemEnvPlace(core.Sandbox{})}
	if sp, _, ok := a.worktreeOf(wt.ID); ok {
		started.StartPlace = sandbox.RemEnvPlace(sp.Sandbox)
		own, started.NoAsking = agentArgs(sp.Sandbox, started.StartPlace, kind, own, mode)
	}
	if kind == core.AgentCodex {
		a.startRemEnvCodex(now, paneID, wt, p, h, remote, own, started, resume, had, mode, ended, before)
		return
	}
	args := []string{"--settings", agent.SandboxSettings(remenv.AgentServerPath, false, nil, nil, mcp.Answers{}, statusline.Line{})}
	args = append(args, own...)
	fork, forkFile := "", ""
	var afresh remEnvForkAgain
	if p.Fork != nil && !p.Saved && core.PlainSessionID(p.Fork.Session) && core.PlainSessionID(p.SessionID) {
		file := macFork
		switch {
		case had != "":
			afresh = remEnvForkAgain{session: p.Fork.Session, macFile: file, here: remEnvForkHere(p, wt)}
		case remEnvForkHere(p, wt):
			fork = p.Fork.Session
		case file == "":
			why := forkMissingWords(core.AgentClaude, p.Fork.Session, hostName(a.State, wt.RemEnv))
			a.apply(now, core.SetPaneStart{PaneID: paneID, Error: why, Conversation: true})
			ended("", errors.New(why))
			return
		default:
			fork, forkFile = p.Fork.Session, file
		}
	}
	goesOn := resume || had != ""
	mustResume := a.mustResume(paneID, goesOn)
	if fork != "" {
		args = append(args, "--resume", fork, "--fork-session", "--session-id", p.SessionID)
	}
	if mode != "" {
		args = append(args, "--permission-mode", mode)
	}
	args = append(args, agent.ClaudeModelArgs(p.Model)...)
	args = append(args, agent.ClaudeEffortArgs(a.remEnvEffort(p, resume))...)
	envIn := agentStartEnvIn{kind: sandbox.KindAgent, agent: core.AgentClaude, pane: paneID, session: p.SessionID, held: true,
		noTrack: a.State.Settings.AskNotToTrack}
	if acc, _, ok := a.State.AccountFor(paneID, core.AgentClaude); ok {
		envIn.gets = acc.AgentGets()
	}
	macDir := expandHome(a.Files, macDirOf(a.State, wt.ID))
	spec := remenv.AgentSpec{WorktreeDir: remote, Image: image.Tag(), Args: args, Docker: h.Docker, ImageUser: remEnvAgentImageUser,
		Volume: wt.AgentFolder()}
	if spec.Docker == "" {
		spec.Docker = remenv.AnswerAccount
	}
	spec.StartID = newStartID()
	if repo, _, err := remEnvWorktreeDirs(h, macDirOf(a.State, wt.ID), wt.Branch); err == nil {
		spec.RepoDir = repo
	}
	var pkgs []string
	var freshen []keyBinding
	tools := false
	toolsPort := remEnvToolsPort()
	var mcpIn *mcpStart
	var toolSpace *core.Space
	toolSettings := a.startSettings(paneID)
	if sp, _, ok := a.worktreeOf(wt.ID); ok {
		toolSpace = &sp
		envIn.sb = sp.Sandbox
		spec.Git, spec.NoNetwork, spec.MemoryMB, spec.CPUs = remEnvSandbox(sp.Sandbox, h, spec.Docker)
		spec.Network = remEnvNetRule(sp.Sandbox)
		acct, why := a.remEnvAgentAccount(paneID, h, core.AgentClaude)
		if why != "" {
			a.apply(now, core.SetPaneStart{PaneID: paneID, Error: why})
			ended("", accountCantBeUsed(errors.New(why)))
			return
		}
		spec.Account = acct
		ran := core.ID("")
		if acct != nil {
			runOn, _, _ := a.State.AccountFor(paneID, core.AgentClaude)
			ran = runOn.ID
			if acct.Kind == remenv.KeySignIn {
				if r, read := a.State.SignInAt(runOn.ID, core.SignInOnRemEnv(h.ID)); read {
					spec.OAuthAccount = oauthAccountOf(r)
				}
			}
			freshen = a.startKeyBindings(h, runOn)
		}
		a.apply(now, core.SetPaneAccountRan{PaneID: paneID, ID: ran})
		pkgs = remEnvPackages(sp.Sandbox.Packages)
		tools = h.Tools && a.remEnvToolsOn(sp)
		a.setToolScope(paneID, a.remEnvToolScope(sp))
		if a.hooks != nil && h.Tools {
			st := a.remEnvMCPStart(paneID, sp, wt, toolsPort, h.MCP, core.AgentClaude)
			mcpIn = &st
		}
	} else {
		spec.Git = remenv.GitReadOnly
	}
	syncOf := claudeSyncFor(envIn.sb)
	if toolSpace != nil {
		syncOf.hold = a.skillHoldFor(*toolSpace, envIn.sb, toolSettings)
	}
	if len(pkgs) > 0 {
		spec.Image = image.PackagesTag(image.Tag(), pkgs)
	}
	store, claudeRel := a.claudeStore(), a.claudeRelease()
	link, fsys := a.RemEnvs.Link, a.Files
	receiver := a.hooks
	var tokens agent.Tokens
	if receiver != nil {
		tokens = receiver.Issue(paneID, tools)
	}
	attachTools := func(id string) {
		a.attachRemEnvTools(h, paneID, id, receiver, tokens)
	}
	attachHooks := func(id string) {
		a.attachRemEnvHooks(h, paneID, id, receiver, tokens)
	}
	keepCfg := func(cfg string) {
		a.post(func() {
			a.remEnvsState().agentCfg[paneID] = cfg
			if s, ok := a.sessions.lookup(paneID); ok {
				s.pasteMac, s.pasteInside = remenv.RemEnvPath(string(h.ID), path.Join(cfg, "bento-paste")), remenv.AgentPasteDir
			}
		})
	}
	stepped := fork != "" && !remEnvForkHere(p, wt)
	if stepped {
		a.clearRemEnvStop(now, paneID)
		a.setStart(now, paneID, core.AgentStart{Began: now, Resume: true, Steps: a.forkSteps(paneID, h, fork, toolSpace)})
	}
	plain := !stepped && had == ""
	if plain {
		a.beginRemEnvStart(now, paneID, core.AgentClaude, toolSpace, resume)
	}
	var made *startMade
	if stepped {
		made = &startMade{dir: remote}
		if h.Facts.Home != "" {
			made.root = path.Join(h.Facts.Home, remenv.AgentsRoot, spec.Volume)
		}
	}
	var run *remEnvRun
	if plain || stepped {
		run = a.newRemEnvRun(paneID, h, spaceNameOf(toolSpace), wt.Branch, sandbox.KindAgent, goesOn)
	}
	checked := func(string, string) {}
	if stepped {
		checked = a.moveCheckedBy(paneID, fork)
	}
	create := func(ctx context.Context, raw remenv.API, tty io.Writer, cols, rows int) (_ string, err error) {
		defer func() { run.failed(err) }()
		var forkArgs []string
		if had == "" {
			say, outcome := a.startSays(paneID, run), "same: its revision is this bento's or it isn't updated by itself"
			updating, notUpdated := say.updating, say.notUpdated
			say.updating = func(to uint64, detail string) {
				outcome = "updated again: " + detail
				updating(to, detail)
			}
			say.notUpdated = func(why string) {
				outcome = "not updated: " + why
				notUpdated(why)
			}
			fresh, release, err := a.remEnvServerFirst(ctx, h, raw, say)
			if err != nil {
				return "", err
			}
			defer release()
			raw = fresh
			checked("bento's server on "+h.Name, outcome)
		}
		api := run.api(raw)
		if made != nil {
			defer func() {
				if err != nil && ctx.Err() != nil {
					err = a.undoStart(raw, h, made)
				}
			}()
		}
		if err := remEnvOwnKey(h, "Claude Code", own); err != nil {
			return "", err
		}
		screen := tty
		if stepped || plain {
			screen = startLog{a: a, pane: paneID}
		}
		run.enter(stepGit, wt.Branch)
		cfg, err := api.AgentConfig(ctx, spec.Volume)
		if err != nil {
			return "", err
		}
		keepCfg(cfg)
		if had != "" {
			if runs, err := a.keptRuns(ctx, api, h, paneID, had, cols, rows); err != nil {
				return "", err
			} else if runs {
				attachHooks(had)
				attachTools(had)
				return had, nil
			}
			if run, err = a.remEnvStartAfresh(ctx, paneID, h, core.AgentClaude, toolSpace, wt.Branch); err != nil {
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
				return remEnvTranscript(ctx, api, cfg, id)
			})
			if err != nil {
				return "", err
			}
			if again.missing {
				why := forkMissingWords(core.AgentClaude, afresh.session, h.Name)
				a.post(func() { a.apply(a.now(), core.SetPaneStart{PaneID: paneID, Error: why, Conversation: true}) })
				return "", errors.New(why)
			}
			if again.fork {
				fork, forkFile = afresh.session, again.file
				forkArgs = []string{"--resume", fork, "--fork-session", "--session-id", p.SessionID}
			}
		}
		if err := remEnvNetHeldNow(ctx, raw, spec.Network, h); err != nil {
			return "", err
		}
		job := moveCopy{pane: paneID, remEnv: h, docker: spec.Docker, pkgs: pkgs, stepped: stepped, log: screen, step: stepImage, run: run, checked: checked}
		if forkFile != "" {
			b, err := readTranscript(fsys, forkFile)
			if err != nil {
				return "", remEnvStepFailed("The conversation it goes on with wasn't read", err)
			}
			dir := path.Join(cfg, "projects", sandbox.ProjectDirName(remote))
			made.madeIfNew(ctx, raw, "the conversation's folder", dir)
			if err := api.MakeDir(ctx, dir); err != nil && !errors.Is(err, fs.ErrExist) {
				return "", err
			}
			job.session, job.file, job.conv, job.made = fork, path.Join(dir, fork+".jsonl"), b, made
		}
		if err := a.copyForStart(ctx, api, job); err != nil {
			return "", err
		}
		var toolsLock string
		var toolNames []string
		if toolSpace != nil {
			if len(toolSpace.Sandbox.Toolchains) > 0 {
				run.enter(stepTools, "")
			}
			said := &toolsSaid{w: screen}
			if toolsLock, toolNames, err = a.remEnvSpaceTools(ctx, api, h, *toolSpace, toolSettings, spec.Image, spec.Docker, said, true); err != nil {
				a.askRemEnvScripts(paneID, err, plain)
				return "", err
			}
			if len(toolNames) > 0 {
				checked("the space's tools on "+h.Name, said.outcome())
			}
		}
		version, err := a.agentVersion(ctx, claudeRel)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(screen, "Readying Claude Code %s for %s…\r\n", version, h.Name)
		run.enter(stepClaude, version)
		dl := run.download("Claude Code", version)
		dir, err := store.Ensure(ctx, version, claudebin.Platform(h.Facts.Arch, false), dl.count)
		dl.close()
		if err != nil {
			return "", err
		}
		program := filepath.Join(dir, "claude")
		sum, err := a.fileSHA256(program)
		if err != nil {
			return "", err
		}
		spec.ClaudeVersion, spec.ClaudeSHA256 = version, sum
		spec.Cols, spec.Rows = cols, rows
		spec.ClaudeJSON = macClaudeJSON(fsys, macDir, remote)
		if there, err := api.HasClaude(ctx, version, spec.ClaudeSHA256); err == nil && !there {
			n, err := a.sendRemEnvClaude(ctx, run, link, h, version, program, spec.ClaudeSHA256, screen)
			if err != nil {
				return "", err
			}
			checked("Claude Code "+version, "sent again: "+remenv.MB(n))
		} else if err == nil {
			checked("Claude Code "+version, "same: "+h.Name+" holds it, by its SHA-256")
		}
		copying := run.line("copy ~/.claude", "ssh", "This Mac is copying ~/.claude to "+h.Name+" over ssh")
		skipped, wrote, err := a.syncRemEnvConfigWrote(ctx, rawAPI(api), cfg, h.Name, syncOf, func(done, total int) {
			copying.count(int64(done), int64(total), core.WaitFiles)
		})
		copying.close()
		if err != nil {
			return "", remEnvStepFailed("Your Claude settings weren't put on "+h.Name, err)
		}
		if syncOf.home {
			src := a.settingsOnRemEnv(h, cfg, claudeBack)
			a.post(func() { a.watchSettings(paneID, src) })
		}
		if wrote == 0 {
			checked("~/.claude", "same: every file there is the Mac's, by its sum")
		} else {
			checked("~/.claude", "sent again: "+plural(wrote, "file", "files"))
		}
		if line := claudeLeftOut(skipped, h.Name); line != "" {
			fmt.Fprintf(screen, "%s\r\n", line)
		}
		hello, err := remEnvStartHello(ctx, api, h)
		if err != nil {
			return "", err
		}
		caps := hello.Capabilities
		var mcpOut mcpStarted
		serves := false
		if (tools || mcpIn != nil) && receiver != nil {
			if remEnvServesTools(caps) {
				serves = true
				if mcpIn != nil {
					mcpOut = a.planMCP(*mcpIn)
					if err := a.swapRemEnvConfig(ctx, api, cfg, remote, mcpOut.swapped, &spec.ClaudeJSON); err != nil {
						return "", remEnvStepFailed("The MCP servers bento stands in front of weren't switched off on "+h.Name, err)
					}
				}
			}
		}
		start := spec
		start.ToolsLock, start.Tools = toolsLock, toolNames
		run.enter(stepVolumes, "")
		line := a.remEnvStatusLine(toolSpace, h.Name)
		start.Args = slices.Clone(spec.Args)
		repo := mcpOut.repo
		if !serves || mcpIn == nil {
			repo = mcp.Answers{}
			a.repoPlugins(&repo, readMCPJSON(a.Files, wt.Path, wt.Path, a.UserSettings))
		}
		start.Args[1] = agent.SandboxSettings(remenv.AgentServerPath, false, nil, nil, repo, line)
		if serves {
			start.Args[1] = agent.SandboxSettings(remenv.AgentServerPath, false, mcpOut.ask, mcpOut.deny, repo, line)
			if flags := remEnvToolArgs(toolsPort, tools, mcpOut.servers, mcpOut.repo.Servers); len(flags) > 0 {
				start.ToolsPort = toolsPort
				start.Args = append(flags, start.Args...)
			}
		}
		start.Args = append(start.Args, agent.StrictMCPFlag)
		if repo.NoRepoSettings {
			start.Args = append(start.Args, agent.RepoSettingsOff...)
		}
		if len(forkArgs) > 0 {
			start.Args = append(slices.Clone(start.Args), forkArgs...)
		}
		if start.Args, err = remEnvOwnConfig(ctx, api, h, remote, start.Args); err != nil {
			return "", err
		}
		if started.NoAsking {
			start.Args = agent.NoWarning(start.Args)
		}
		if !serves || mcpIn == nil || !h.MCP {
			var off bool
			if start.Args, off = remEnvConnectorsOff(start.Args); !off {
				return "", fmt.Errorf("Claude Code on %s doesn't start: bento has no settings of its own in its command line to switch the account's claude.ai connectors off in, and they would run there without asking", h.Name)
			}
		}
		if fork == "" {
			session, gone, err := remEnvSessionArgs(ctx, api, cfg, p.SessionID, goesOn, mustResume, h.Name)
			if err != nil {
				return "", err
			}
			if gone != "" {
				a.post(func() { a.apply(a.now(), conversationGone(paneID, core.AgentClaude, gone)) })
				return "", errors.New("claude's conversation " + gone)
			}
			start.Args = append(start.Args, session...)
		}
		if slices.Contains(caps, remenvapi.AgentsOwnFiles) {
			remEnvOwnFiles(&start)
		} else if start.Args, err = remEnvArgFiles(ctx, api, cfg, remEnvArgOwn(h, paneID), start.Args); err != nil {
			return "", remEnvStepFailed("The agent's settings weren't put on "+h.Name, err)
		}
		if err := remEnvArgvJSON(h, start.Args); err != nil {
			return "", err
		}
		a.withSpaceEnv(caps, envIn, &start)
		if made != nil {
			made.mu.Lock()
			made.asked = true
			made.mu.Unlock()
		}
		run.enter(stepContainer, "")
		handed, err := a.freshenRemEnvKeysN(ctx, api, h, freshen, stepped)
		if err != nil {
			return "", err
		}
		if handed > 0 {
			checked("the keys", "handed over again: "+plural(handed, "key", "keys"))
		}
		asks, err := a.startGateThere(ctx, paneID, started)
		if err != nil {
			return "", err
		}
		if asks {
			start.Args = agent.AskingArgs(kind, start.Args)
		}
		run.enter(core.StepContainerStarting, "")
		called := run.call("start", "starting the container")
		id, err := api.StartAgent(ctx, start)
		called(err)
		if errors.Is(err, remenv.ErrNoClaude) {
			if _, err := a.sendRemEnvClaude(ctx, run, link, h, version, program, spec.ClaudeSHA256, screen); err != nil {
				return "", err
			}
			id, err = api.StartAgent(ctx, start)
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
		fmt.Fprintf(screen, "Starting claude in a container on %s…\r\n", h.Name)
		run.started()
		if stepped {
			a.post(func() { a.claudeStarting(a.now(), paneID, true, fork) })
		}
		if plain {
			a.post(func() { a.claudeStarting(a.now(), paneID, resume, "") })
		}
		attachHooks(id)
		if start.ToolsPort != 0 {
			attachTools(id)
		}
		return id, nil
	}
	create = a.acrossDrops(paneID, h, made, create)
	var waitFresh func(ctx context.Context) (remenv.API, func(), error)
	if stepped {
		waitFresh = a.waitFirstLink(paneID, h)
	}
	create = a.remEnvStartFails(paneID, a.remEnvCancellable(paneID, afterReplaced(before, h.Name, create)))
	s := a.serverTerminalStopping(paneID, h, a.paneGrid(paneID, had != ""), a.noteCancel(paneID, create), a.keepRemEnvPaneTerm(paneID, h), a.remEnvPaneLink(paneID), waitFresh, ended, a.remEnvStartStops(paneID, h.Name, "claude", had != ""))
	if s == nil {
		return
	}
	sess := &session{term: s, started: now}
	a.attachRun(sess, paneID, core.AgentClaude)
	a.sessions.put(paneID, sess)
}

func remEnvClaudeJSON(mine []byte, macDir, remote string) string {
	var keys map[string]json.RawMessage
	if json.Unmarshal([]byte(claudeJSONKeys(mine, macDir, macDir)), &keys) != nil {
		_ = json.Unmarshal([]byte(claudeJSONKeys(nil, remote, "")), &keys)
	}
	var projects map[string]json.RawMessage
	if raw, ok := keys["projects"]; ok && json.Unmarshal(raw, &projects) == nil {
		if trust, ok := projects[macDir]; ok {
			b, _ := json.Marshal(map[string]json.RawMessage{remote: trust})
			keys["projects"] = b
		} else {
			delete(keys, "projects")
		}
	}
	for k := range keys {
		if !slices.Contains(remenv.ClaudeJSONKeys, k) {
			delete(keys, k)
		}
	}
	b, _ := json.Marshal(keys)
	return string(b)
}

func macDirOf(s *core.State, wt core.ID) string {
	for _, sp := range s.Spaces {
		for _, w := range sp.Worktrees {
			if w.ID == wt {
				return sp.Path
			}
		}
	}
	return ""
}

func (a *App) defaultPlaceRow(sp core.Space, row core.ApprovalItem, continues bool) error {
	p := row.Params
	if continues || core.InWorktree(row) || strings.TrimSpace(p["place"]) != "" {
		return nil
	}
	h, why, ok := a.State.DefaultPlace(sp.ID, a.now())
	switch {
	case ok:
		p["place"] = h.Name
	case why != "":
		return fmt.Errorf("%s, %s's default place for new worktrees, %s; place %q starts this one on this Mac instead", h.Name, sp.Name, why, core.ThisMac)
	}
	return nil
}

func (a *App) placeOf(place string) (core.ID, error) {
	place = strings.TrimSpace(place)
	if place == "" || core.NamesThisMac(place) {
		return "", nil
	}
	h, ok := a.State.RemEnvByName(place)
	if !ok {
		return "", fmt.Errorf("no remote environment named %q: list_remote_environments lists them", place)
	}
	return h.ID, nil
}

func (a *App) bringToMac(ctx context.Context, remEnvDir, macDir, rev string, seen func(bringSeen)) (string, error) {
	return a.bringToMacRef(ctx, remEnvDir, macDir, rev, fromRemEnvRefs+"push", seen)
}

const fromRemEnvRefs = "refs/bento/from-remote-environment/"

func (a *App) bringToMacRef(ctx context.Context, remEnvDir, macDir, rev, into string, seen func(bringSeen)) (string, error) {
	return a.bringToMacRefSince(ctx, remEnvDir, macDir, rev, into, "", seen)
}

func (a *App) bringToMacRefSince(ctx context.Context, remEnvDir, macDir, rev, into, since string, seen func(bringSeen)) (string, error) {
	if rev == "" {
		rev = "HEAD"
	}
	return a.bringBundled(ctx, remEnvDir, macDir, "HEAD", rev, into, since, seen)
}

func (a *App) bringRefToMac(ctx context.Context, remEnvDir, macDir, ref, into string) (string, error) {
	return a.bringBundled(ctx, remEnvDir, macDir, ref, "HEAD", into, "", nil)
}

func (a *App) bringBundled(ctx context.Context, remEnvDir, macDir, rev, want, into, since string, seen func(bringSeen)) (string, error) {
	mac := a.realAt(macDir)
	old := git.Ref(strings.TrimSuffix(fromRemEnvRefs, "/"))
	if refs, err := mac.Resolve(ctx, old); err == nil && refs[old] != "" {
		if err := mac.UpdateRef(ctx, old, "", refs[old], "bento: refs/bento/from-remote-environment is a folder now"); err != nil {
			return "", err
		}
	}
	got := func(revs ...string) error {
		f, err := a.Files.CreateTemp("", "bento-remenv-*.bundle")
		if err != nil {
			return err
		}
		name := f.Name()
		defer func() { _ = a.Files.Remove(name) }()
		var shown time.Time
		said := func(b bringSeen) {
			if seen == nil {
				return
			}
			if now := a.now(); b.packing || b.done == 0 || !b.down.IsZero() || now.Sub(shown) >= countMinGap {
				shown = now
				seen(b)
			}
		}
		var last bringSeen
		err = a.bundleFrom(ctx, remEnvDir, f, func(b bringSeen) { last = b; said(b) }, revs...)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return fmt.Errorf("bundling the commits in the remote environment: %w", err)
		}
		if seen != nil {
			seen(last)
		}
		return mac.FetchBundle(ctx, name, "+"+rev+":"+into)
	}
	var err error
	if since != "" {
		err = got(rev, "--not", "--remotes", since)
	}
	if since == "" || err != nil && ctx.Err() == nil {
		err = got(rev, "--not", "--remotes")
	}
	if errors.Is(err, git.ErrBundleBase) || err != nil && strings.Contains(err.Error(), "empty bundle") {
		err = got(rev)
	}
	if err != nil {
		return "", err
	}
	refs, err := mac.Resolve(ctx, git.Ref(into))
	if err != nil {
		return "", err
	}
	head := string(refs[git.Ref(into)])
	if want != "HEAD" && len(want) >= 40 && want != head {
		if ok, err := mac.IsAncestor(ctx, git.Oid(want), git.Oid(head)); err != nil || !ok {
			return "", fmt.Errorf("the remote environment's bundle doesn't hold %s", want)
		}
		return want, nil
	}
	return head, nil
}

func remEnvSandbox(sb core.Sandbox, h core.RemEnv, docker remenv.DockerAnswer) (git string, noNetwork bool, memoryMB int, cpus float64) {
	f := h.Facts
	switch {
	case sb.Git == core.GitHidden:
		git = remenv.GitHidden
	case sb.Git == core.GitCommit && sb.Worktrees == core.WorktreesWrite && h.Revision >= remenvapi.GitMainSince:
		git = remenv.GitCommitMain
	case sb.Git == core.GitCommit:
		git = remenv.GitCommit
	default:
		git = remenv.GitReadOnly
	}
	noNetwork = sb.NoNetworkOnRemEnv()
	memoryMB, cpus = sb.Limits.MemoryMB, sb.Limits.CPUs
	if memoryMB == 0 && sb.Limits.MemoryPct > 0 && f.Memory > 0 {
		memoryMB = int(f.Memory >> 20 * int64(sb.Limits.MemoryPct) / 100)
	}
	if cpus == 0 && sb.Limits.CPUsPct > 0 && f.Cores > 0 {
		cpus = float64(f.Cores) * float64(sb.Limits.CPUsPct) / 100
	}
	if !remenv.CPULimitHolds(f, docker) {
		cpus = 0
	}
	return git, noNetwork, memoryMB, cpus
}

func remEnvNetNeedsParts(r *remenv.NetRule) bool {
	return r != nil && r.Mode != remenv.NetNoLocal && r.Mode != remenv.NetListed
}

func remEnvNetHeld(r *remenv.NetRule, rev uint64, h core.RemEnv) error {
	if !remEnvNetNeedsParts(r) || rev >= core.RemEnvNetPartsSince {
		return nil
	}
	return &remenv.Failed{Sentence: h.NeedsNewerServer("This space's network")}
}

func remEnvNetHeldNow(ctx context.Context, api remenv.API, r *remenv.NetRule, h core.RemEnv) error {
	if !remEnvNetNeedsParts(r) {
		return nil
	}
	hello, err := api.Hello(ctx)
	if err != nil {
		return err
	}
	return remEnvNetHeld(r, hello.Revision, h)
}

func remEnvNetRule(sb core.Sandbox) *remenv.NetRule {
	p, ok := sb.NetParts()
	if !ok || p.Open() {
		return nil
	}
	r := &remenv.NetRule{Mode: string(sandbox.GateParts(p).Mode())}
	for _, e := range sb.Except {
		r.Allow = append(r.Allow, e.Address)
	}
	return r
}

func (a *App) macTranscript(session string) string {
	if !core.PlainSessionID(session) {
		return ""
	}
	home, err := a.macClaudeHome()
	if err != nil {
		return ""
	}
	matches := agent.TranscriptFiles(a.Files, home, session+".jsonl")
	if len(matches) == 0 {
		return ""
	}
	return matches[0]
}

func remEnvForksFromMac(p core.Pane, wt core.Worktree) bool {
	return p.Fork != nil && !p.Saved && core.PlainSessionID(p.Fork.Session) && core.PlainSessionID(p.SessionID) && !remEnvForkHere(p, wt)
}

func (a *App) remEnvForkFile(pane core.ID, session string, resume bool) (string, bool) {
	if file, ok := a.remEnvForkFiles[pane]; ok {
		delete(a.remEnvForkFiles, pane)
		return file, true
	}
	gen := a.stopGen[pane]
	a.background(func() {
		file := a.macTranscript(session)
		a.post(func() {
			if _, _, _, ok := a.State.Pane(pane); !ok || a.stopGen[pane] != gen {
				return
			}
			if a.remEnvForkFiles == nil {
				a.remEnvForkFiles = map[core.ID]string{}
			}
			a.remEnvForkFiles[pane] = file
			a.startAgent(a.now(), pane, resume)
		})
	})
	return "", false
}

func hostName(s *core.State, id core.ID) string {
	if h, ok := s.RemEnv(id); ok {
		return h.Name
	}
	return "a remote environment"
}

func (a *App) bringToRemEnv(ctx context.Context, macDir, remEnvDir string, sizes ...func(int64)) (string, error) {
	return a.bringRefToRemEnv(ctx, macDir, remEnvDir, "HEAD", sizes...)
}

func (a *App) bringRefToRemEnv(ctx context.Context, macDir, remEnvDir, ref string, sizes ...func(int64)) (string, error) {
	mac, remEnv := a.realAt(macDir), a.realAt(remEnvDir)
	refs, err := mac.Resolve(ctx, git.Ref(ref))
	if err != nil {
		return "", err
	}
	head := string(refs[git.Ref(ref)])
	if head == "" {
		return "", fmt.Errorf("%s isn't in this Mac's checkout", ref)
	}
	_, _, common, ok := git.FoldersOf(remEnv)
	if !ok {
		return "", errors.New("the remote environment's repository isn't open")
	}
	file := common + "/bento-from-mac.bundle"
	sentRef := ""
	if id, _, ok := remenv.SplitRemEnvPath(remEnvDir); ok && sentIDRe.MatchString(id) {
		sentRef = "refs/bento/sent/" + id
	}
	sent := ""
	if sentRef != "" {
		if refs, err := mac.Resolve(ctx, git.Ref(sentRef)); err == nil {
			sent = string(refs[git.Ref(sentRef)])
		}
	}
	got := func(revs ...string) error {
		var buf bytes.Buffer
		if err := mac.Bundle(ctx, &buf, revs...); err != nil {
			return fmt.Errorf("bundling the commits on this Mac: %w", err)
		}
		b := buf.Bytes()
		for _, f := range sizes {
			f(int64(len(b)))
		}
		id, _, there := remenv.SplitRemEnvPath(remEnvDir)
		if there {
			defer a.sendingTo(core.ID(id))()
		}
		began := a.now()
		if err := a.remEnvFiles.seedInto(ctx, file, b); err != nil {
			return fmt.Errorf("sending the commits: %w", err)
		}
		if there {
			a.noteLinkSpeed(core.ID(id), int64(len(b)), a.now().Sub(began))
		}
		defer func() { _ = a.Files.Remove(file) }()
		return remEnv.FetchBundle(ctx, file, "+"+ref+":refs/bento/from-mac")
	}
	if sent == head {
		if ok, err := remEnv.IsAncestor(ctx, git.Oid(head), git.Oid(head)); err == nil && ok {
			return head, nil
		}
		sent = ""
	}
	err = got(bringRevs(ref, sent)...)
	if errors.Is(err, git.ErrBundleBase) || err != nil && strings.Contains(err.Error(), "empty bundle") {
		err = got(ref, "--not", "--remotes")
	}
	if errors.Is(err, git.ErrBundleBase) || err != nil && strings.Contains(err.Error(), "empty bundle") {
		err = got(ref)
	}
	if err != nil {
		return "", err
	}
	if sentRef != "" {
		_ = mac.UpdateRef(ctx, git.Ref(sentRef), git.Oid(head), git.Oid(sent), "bento: sent to a host")
	}
	return head, nil
}

var sentIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func bringRevs(ref, sent string) []string {
	revs := []string{ref, "--not", "--remotes"}
	if sent != "" {
		revs = append(revs, sent)
	}
	return revs
}

var remEnvPackageRe = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]*(=[A-Za-z0-9.+~:-]+)?$`)

func remEnvForkHere(p core.Pane, wt core.Worktree) bool {
	return p.Fork != nil && wt.RemEnv != "" && p.Fork.Dir == wt.Path
}

func remEnvPackages(list []string) []string {
	var out []string
	for _, p := range list {
		if remEnvPackageRe.MatchString(p) {
			out = append(out, p)
		}
	}
	return out
}

func (a *App) remEnvDockerGone(id core.ID) {
	h, ok := a.State.RemEnv(id)
	if !ok || h.Setup.State != core.SetupDone {
		return
	}
	_ = a.Dispatch(a.now(), core.SetRemEnvSetup{ID: id, Setup: core.RemEnvSetup{State: core.SetupLooked}})
	a.RelookRemEnv(id)
}

func (a *App) remEnvNoDocker(id core.ID, err error) error {
	if errors.Is(err, remenv.ErrNoDocker) {
		a.post(func() { a.remEnvDockerGone(id) })
	}
	return err
}

func deliverRemEnvHook(r *agent.Receiver, tokens agent.Tokens, event string, body []byte) []byte {
	return deliverRemEnvHookCtx(context.Background(), r, tokens, event, body)
}

func deliverRemEnvHookCtx(ctx context.Context, r *agent.Receiver, tokens agent.Tokens, event string, body []byte) []byte {
	if event == remenv.HookBlocked {
		body, ok := remenv.BlockedEntries(body)
		if !ok {
			return nil
		}
		return r.DeliverCtx(ctx, tokens, agent.HookBlocked, body)
	}
	if !remenv.AgentHook(event) {
		return nil
	}
	if event == remenv.HookClipboard || event == remenv.HookBrowser {
		var text string
		if json.Unmarshal(body, &text) != nil || text == "" || len(text) > remenv.MaxClipboard {
			return nil
		}
		body = []byte(text)
	}
	return r.DeliverCtx(ctx, tokens, event, body)
}

type countWriter struct {
	w  io.Writer
	n  int64
	on func(int64)
}

func (c *countWriter) Write(b []byte) (int, error) {
	n, err := c.w.Write(b)
	c.n += int64(n)
	if c.on != nil {
		c.on(c.n)
	}
	return n, err
}

func (a *App) forkSteps(paneID core.ID, h core.RemEnv, session string, sp *core.Space) []core.StartStep {
	code := "only what " + h.Name + " doesn't have"
	st := a.remEnvsState()
	st.mu.Lock()
	if w := st.forkCode[session]; w != "" {
		code = w
	}
	st.mu.Unlock()
	now := a.now()
	steps := []core.StartStep{
		{Name: "Code", State: core.StepDone, Detail: code},
		{Name: "Conversation", State: core.StepNow, Began: now, Detail: "to " + h.Name},
	}
	return append(steps, a.remEnvPlan(paneID, core.AgentClaude, sp, sandbox.KindAgent, true)...)
}

func (a *App) stepDetail(paneID core.ID, name, detail string) {
	st, ok := a.startOf(paneID)
	if !ok || !st.Active() {
		return
	}
	st.Steps = slices.Clone(st.Steps)
	for i := range st.Steps {
		if st.Steps[i].Name == name {
			st.Steps[i].Detail = detail
		}
	}
	a.setStart(a.now(), paneID, st)
}

func (a *App) addForkCode(session, remEnv, words string) {
	st := a.remEnvsState()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.forkCode == nil {
		st.forkCode = map[string]string{}
	}
	if st.forkCode[session] == "" {
		st.forkCode[session] = "only what " + remEnv + " doesn't have"
	}
	st.forkCode[session] += " · " + words
}

func (a *App) noteForkCode(session, words string) {
	st := a.remEnvsState()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.forkCode == nil {
		st.forkCode = map[string]string{}
	}
	st.forkCode[session] = words
}

func remEnvWorktreeFailed(wt, remEnv string, err error) string {
	sentence := wt + " wasn't made on " + remEnv
	if words := said.Of(err); strings.HasPrefix(words, "git ") {
		return sentence + ". " + words
	}
	return remenv.After(sentence, err)
}

func unreachedRemote(words string) bool {
	for _, w := range []string{"Could not resolve host", "could not read Username", "Permission denied (", "Connection refused", "Connection timed out", "Authentication failed", "Repository not found", "Network is unreachable", "Could not read from remote repository",
		"Host key verification failed", "No route to host", "Too many authentication failures", "kex_exchange_identification", "Connection closed by", "Connection reset by", "Unable to negotiate with",
		"and the repository exists."} {
		if strings.Contains(words, w) {
			return true
		}
	}
	return false
}

func (a *App) seedRemEnv(ctx context.Context, api remenv.API, dir, remEnv, origin, base string, told func(remenv.Progress)) (string, error) {
	repo := a.realAt(dir)
	refs, err := repo.Refs(ctx, "refs/remotes/origin/", "refs/heads/")
	if err != nil {
		return "", err
	}
	var revs []string
	branches, hasBase := 0, false
	for _, r := range refs {
		name := string(r.Name)
		if rest, ok := strings.CutPrefix(name, "refs/remotes/origin/"); ok && r.Symref == "" && rest != "HEAD" {
			revs = append(revs, name)
			branches++
			hasBase = hasBase || rest == base
		}
	}
	extra := ""
	if !hasBase && base != "" && slices.ContainsFunc(refs, func(r git.RefInfo) bool { return string(r.Name) == "refs/heads/"+base }) {
		revs, extra = append(revs, "refs/heads/"+base), base
	}
	if len(revs) == 0 {
		return "", fmt.Errorf("%s can't reach the remote, and this Mac has none of origin's branches to send it", remEnv)
	}
	return a.sendSeed(ctx, api, repo, revs, func(size int64) string { return seedWords(remEnv, origin, branches, extra, size) }, nil, told)
}

func (a *App) seedNoOrigin(ctx context.Context, api remenv.API, h core.RemEnv, dir, repoThere string, told func(remenv.Progress)) (string, error) {
	mac := a.realAt(dir)
	heads, err := mac.Refs(ctx, "refs/heads/")
	if err != nil {
		return "", err
	}
	branches := 0
	for _, r := range heads {
		if r.Symref == "" {
			branches++
		}
	}
	if branches == 0 {
		return "", errors.New(filepath.Base(dir) + " has no commits yet: there is nothing to start a worktree from")
	}
	revs := []string{"--branches"}
	if have := a.tipsThere(ctx, mac, repoThere); len(have) > 0 {
		revs = append(append(revs, "--not"), have...)
	}
	room := func(size int64) error {
		st, err := api.Stats(ctx, h.Docker)
		if err != nil || st.DiskTotal == 0 || st.DiskFree >= size {
			return nil
		}
		return fmt.Errorf("%s has %s free; %s is %s", h.Name, remenv.MB(st.DiskFree), filepath.Base(dir), remenv.MB(size))
	}
	return a.sendSeed(ctx, api, mac, revs, func(size int64) string {
		return fmt.Sprintf("%s has no remote %s clones: this Mac sends %s, %s", filepath.Base(dir), h.Name, plural(branches, "branch", "branches"), remenv.MB(size))
	}, room, told)
}

func (a *App) tipsThere(ctx context.Context, mac git.Real, repoThere string) []string {
	refs, err := a.gitAt(repoThere).Refs(ctx, "refs/remotes/origin/")
	if err != nil {
		return nil
	}
	var have []string
	for _, r := range refs {
		if r.Symref != "" || r.Oid == "" || slices.Contains(have, string(r.Oid)) {
			continue
		}
		if ok, err := mac.IsAncestor(ctx, r.Oid, r.Oid); err == nil && ok {
			have = append(have, string(r.Oid))
		}
	}
	return have
}

func (a *App) sendSeed(ctx context.Context, api remenv.API, repo git.Real, revs []string, words func(size int64) string, room func(size int64) error, told func(remenv.Progress)) (string, error) {
	f, err := a.Files.CreateTemp("", "bento-seed-*.bundle")
	if err != nil {
		return "", err
	}
	name := f.Name()
	defer func() { _ = a.Files.Remove(name) }()
	h := sha256.New()
	cw := &countWriter{w: io.MultiWriter(f, h)}
	err = repo.Bundle(ctx, cw, revs...)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil && strings.Contains(err.Error(), "empty bundle") {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("bundling the repository on this Mac: %w", err)
	}
	total := cw.n
	if room != nil {
		if err := room(total); err != nil {
			return "", err
		}
	}
	told(remenv.Progress{Step: "clone", Text: words(total)})
	r, err := a.Files.Open(name)
	if err != nil {
		return "", err
	}
	defer r.Close()
	return api.Seed(ctx, r, hex.EncodeToString(h.Sum(nil)), func(n int64) {
		told(remenv.Progress{Step: "clone", Text: "sending: " + remenv.MB(n) + " of " + remenv.MB(total), Done: n, Total: total})
	})
}

func seedWords(remEnv, origin string, branches int, base string, size int64) string {
	what := "origin's " + plural(branches, "branch", "branches")
	if base != "" {
		what += " and the branch " + base
	}
	return remEnv + " can't reach " + remoteHost(origin) + ": this Mac sends " + what + ", " + remenv.MB(size)
}

func remoteHost(origin string) string {
	if u, err := url.Parse(origin); err == nil && u.Host != "" {
		return u.Hostname()
	}
	if at := strings.Index(origin, "@"); at >= 0 {
		origin = origin[at+1:]
	}
	if h, _, ok := strings.Cut(origin, ":"); ok {
		return h
	}
	return "the remote"
}

func (a *App) joinRemEnvAgent(now time.Time, paneID core.ID, h core.RemEnv, p core.Pane, kind core.AgentKind) {
	if _, running := a.sessions.lookup(paneID); running {
		a.closeSession(paneID)
	}
	term, from := p.RemEnvTerm, p.JoinedFrom
	receiver := a.hooks
	var tokens agent.Tokens
	if receiver != nil {
		tokens = receiver.Issue(paneID, false)
	}
	create := func(ctx context.Context, api remenv.API, tty io.Writer, cols, rows int) (string, error) {
		exited, err := api.ResizeTerminal(ctx, term, cols, rows)
		if err != nil {
			return "", err
		}
		if exited {
			ended := fmt.Sprintf("The agent %s started has ended on %s.", from, h.Name)
			a.post(func() {
				if _, _, _, ok := a.State.Pane(paneID); ok {
					a.apply(a.now(), core.SetPaneStart{PaneID: paneID, Error: ended, Attach: true, At: a.now()})
				}
			})
			return "", &remenv.Failed{Sentence: ended}
		}
		if receiver != nil {
			a.attachRemEnvHooks(h, paneID, term, receiver, tokens)
		}
		a.post(func() {
			if _, _, p, ok := a.State.Pane(paneID); ok && p.StartError != "" {
				a.apply(a.now(), core.SetPaneStart{PaneID: paneID, At: a.now(), Attach: true})
			}
		})
		return term, nil
	}
	s := a.serverTerminalWith(paneID, h, a.paneGrid(paneID, true), create, a.keepRemEnvPaneTermOf(paneID, h, true), a.remEnvPaneLink(paneID))
	if s == nil {
		return
	}
	sess := &session{term: s, started: now}
	a.attachRun(sess, paneID, kind)
	a.sessions.put(paneID, sess)
}

func (a *App) branchSurelyAbsent(ctx context.Context, repo, branch string) bool {
	ref := git.Ref("refs/heads/" + branch)
	tips, err := a.gitAt(repo).Resolve(ctx, ref)
	return err == nil && tips[ref] == ""
}

func (a *App) madeForNothing(ctx context.Context, repo string, spec remenv.WorktreeSpec, absent bool) bool {
	if spec.Existing || !absent {
		return false
	}
	at := "origin/HEAD"
	if spec.Base != "" {
		at = "origin/" + spec.Base
	}
	if spec.Start != "" {
		at = spec.Start
	}
	ref, from := git.Ref("refs/heads/"+spec.Branch), git.Ref(at)
	tips, err := a.gitAt(repo).Resolve(ctx, ref, from)
	return err == nil && tips[ref] != "" && tips[ref] == tips[from]
}

func branchLeftWords(branch, place string) string {
	return "A branch named " + branch + " was left on " + place + " as it was: bento removes only a branch it made itself."
}

type remEnvForkAgain struct {
	session, macFile string
	macRel           string
	here             bool
}

type forkAgain struct {
	fork, missing bool
	file          string
}

func (f remEnvForkAgain) decide(ctx context.Context, own string, there func(context.Context, string) (bool, error)) (forkAgain, error) {
	if f.session == "" {
		return forkAgain{}, nil
	}
	mine := false
	var err error
	if core.PlainSessionID(own) {
		mine, err = there(ctx, own)
	}
	if err != nil || mine {
		return forkAgain{}, err
	}
	seen := f.here
	if !seen {
		if seen, err = there(ctx, f.session); err != nil {
			return forkAgain{}, err
		}
	}
	switch {
	case seen:
		return forkAgain{fork: true}, nil
	case f.macFile != "":
		return forkAgain{fork: true, file: f.macFile}, nil
	}
	return forkAgain{missing: true}, nil
}

func forkMissingWords(kind core.AgentKind, session, place string) string {
	return kind.Name() + "'s conversation " + session + ", which this tab goes on with, has no transcript on this Mac, so it can't go on on " + place + "; bento starts no new one in its place"
}
