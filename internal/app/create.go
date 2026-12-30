package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type creations struct {
	running map[string]*createRun
	typing  map[core.ID]*createRun
	given   map[core.ID]*createRun
	back    []core.NewWorktree
	cut     []core.NewWorktree
}

type createRun struct {
	space                 core.ID
	spaceName             string
	remEnv                core.ID
	sentFromMac           bool
	failedAs              string
	failedWhy             string
	updateOn              core.ID
	main                  core.ID
	dir                   string
	branch, base          string
	pr                    int
	remote, repo          string
	head, headRepo        string
	words                 forge.Words
	asIs                  bool
	tab                   core.PaneKind
	prompt                string
	images                []core.PromptImage
	effort                string
	pick, model           string
	sandbox               *core.SandboxType
	account               core.ID
	agentName             string
	parent                core.ID
	startFrom             core.ID
	background            bool
	fronted               bool
	sheet, reopened       bool
	noTab                 bool
	moves                 bool
	moveOf                core.ID
	made, agent           core.ID
	inFolder, noGit       bool
	stopped               bool
	trying                bool
	stage                 core.TaskStage
	asked                 time.Time
	waited                time.Duration
	fromDefault           bool
	defaultBranch         string
	local                 string
	lead                  gitdiff.LocalBase
	startAt               string
	settings              worktree.Settings
	notice                core.ID
	started               time.Time
	actor                 analytics.Actor
	fromWorktree, fromTab core.ID
	cancelled             bool
	toTerminal            bool
	cancel                context.CancelFunc
	noTerminal            string
	existing              bool
	madeIn                string
	place                 string
	real                  string
	held                  *quitHeld
	heldOn                string

	mu     sync.Mutex
	posted bool
	steps  []core.ProgressStep
	hook   string
	output strings.Builder
}

const DoneCreateFor = DoneNoticeFor

func createKey(space core.ID, branch string) string { return string(space) + "\x00" + branch }

func (r *createRun) stepName(kind string, state core.StepState) string {
	switch kind {
	case core.CreateStepAdd:
		switch state {
		case core.StepNow:
			return "Adding the worktree"
		case core.StepDone:
			return "Added the worktree"
		case core.StepFailed:
			return "Could not add the worktree"
		}
		return "Add the worktree"
	case core.CreateStepCopy:
		what := cmp.Or(r.spaceName, "the repository") + " from this Mac"
		switch state {
		case core.StepNow:
			return "Copying " + what
		case core.StepDone:
			return "Copied " + what
		case core.StepFailed:
			return "Could not copy " + what
		}
		return "Copy " + what
	case core.CreateStepHook:
		switch state {
		case core.StepNow:
			return "Running " + r.hook
		case core.StepDone:
			return "Ran " + r.hook
		case core.StepFailed:
			return r.hook + " failed"
		}
		return "Run " + r.hook
	case core.CreateStepFetch:
		if r.fromDefault {
			switch state {
			case core.StepNow:
				return "Fetching origin's default branch"
			case core.StepDone:
				if r.local != "" {
					return "Started from local " + r.defaultBranch
				}
				if r.lead.Own > 0 {
					return startFromLocal(r.defaultBranch, r.lead)
				}
				return "Start from origin/" + r.defaultBranch
			case core.StepFailed:
				return "Could not fetch origin's default branch"
			}
			return "Fetch origin's default branch"
		}
		pr := r.words.PR + " " + r.words.Ref(r.pr)
		switch state {
		case core.StepNow:
			return "Fetching " + pr + " from " + r.remote
		case core.StepDone:
			return "Fetched " + pr
		case core.StepFailed:
			return "Could not fetch " + pr
		}
		return "Fetch " + pr
	case core.CreateStepAgent:
		if r.tab == core.PaneShell {
			switch state {
			case core.StepNow:
				return "Opening a shell"
			case core.StepDone:
				return "Opened a shell"
			}
			return "Open a shell"
		}
		switch state {
		case core.StepNow:
			return "Starting " + r.agentName
		case core.StepDone:
			return "Started " + r.agentName
		}
		return "Start " + r.agentName
	case core.CreateStepTask:
		switch state {
		case core.StepNow:
			return "Typing in your task"
		case core.StepDone:
			return "Typed in your task"
		case core.StepFailed:
			return "Your task was not typed in"
		}
		return "Type in your task"
	}
	return kind
}

func (r *createRun) newStep(kind string) core.ProgressStep {
	s := core.ProgressStep{Kind: kind, Name: r.stepName(kind, core.StepTodo)}
	if kind == core.CreateStepFetch {
		s.Who = "origin"
		if !r.fromDefault {
			s.Who = r.remote
		}
	}
	if kind == core.CreateStepHook {
		s.QuietAfter = core.PushHookQuiet
		s.QuietText = "Nothing printed for 30 s. A script that asks a question needs a terminal."
		s.QuietAction = r.inTerminal()
		return s
	}
	s.QuietAfter = core.SilentAfter
	switch kind {
	case core.CreateStepFetch:
		s.QuietText = s.Who + " has sent nothing for 30 s. Check the network, or press Cancel."
	case core.CreateStepCopy:
		s.QuietText = "Nothing has gone over ssh for 30 s. Check the network, or press Cancel."
	case core.CreateStepAdd:
		s.QuietText = "git has printed nothing for 30 s. A large checkout takes a while. A git hook that asks a question needs a terminal."
		s.QuietAction = r.inTerminal()
	case core.CreateStepAgent:
		who := r.agentName
		if r.tab == core.PaneShell {
			who = "The shell"
		}
		s.QuietText = who + " hasn't started in 30 s. Its tab shows the step it is at."
	case core.CreateStepTask:
		s.QuietText = r.agentName + " has shown nothing for 30 s. It gets your task when it is ready."
	}
	return s
}

func (r *createRun) inTerminal() *core.NoticeAction {
	return &core.NoticeAction{Label: "Run in Terminal", Cmd: core.CreateInTerminal{SpaceID: r.space, Branch: r.branch, Base: r.base}, Quiet: true, Off: r.noTerminal}
}

func (r *createRun) begin(kind string, at time.Time) {
	i := slices.IndexFunc(r.steps, func(s core.ProgressStep) bool { return s.Kind == kind })
	if i < 0 {
		i = max(len(r.steps)-1, 0)
		r.steps = slices.Insert(r.steps, i, r.newStep(kind))
	}
	if r.steps[i].State != core.StepTodo {
		return
	}
	for j := range r.steps {
		if s := &r.steps[j]; s.UnderWay() {
			s.State, s.End, s.Name = core.StepDone, at, r.stepName(s.Kind, core.StepDone)
		}
	}
	r.steps[i].State, r.steps[i].Start, r.steps[i].Name = core.StepNow, at, r.stepName(kind, core.StepNow)
}

func (r *createRun) copying(at time.Time) {
	add := slices.IndexFunc(r.steps, func(s core.ProgressStep) bool { return s.Kind == core.CreateStepAdd })
	if slices.ContainsFunc(r.steps, func(s core.ProgressStep) bool { return s.Kind == core.CreateStepCopy }) || add < 0 {
		r.begin(core.CreateStepCopy, at)
		return
	}
	if r.steps[add].State == core.StepNow {
		r.steps[add].State, r.steps[add].Start, r.steps[add].Name = core.StepTodo, time.Time{}, r.stepName(core.CreateStepAdd, core.StepTodo)
	}
	r.steps = slices.Insert(r.steps, add, r.newStep(core.CreateStepCopy))
	r.begin(core.CreateStepCopy, at)
}

func (r *createRun) end(at time.Time, failed bool, name string) {
	for i := range r.steps {
		s := &r.steps[i]
		if !s.UnderWay() {
			continue
		}
		s.End, s.Sub, s.Asks = at, "", ""
		if !failed {
			s.State, s.Name = core.StepDone, r.stepName(s.Kind, core.StepDone)
			return
		}
		s.State, s.Name = core.StepFailed, r.stepName(s.Kind, core.StepFailed)
		if name != "" {
			s.Name = name
		}
		r.steps = r.steps[:i+1]
		return
	}
}

func (r *createRun) follow(at time.Time, st core.TaskStage) bool {
	task := slices.IndexFunc(r.steps, func(s core.ProgressStep) bool { return s.Kind == core.CreateStepTask })
	if task < 0 || st == r.stage {
		return false
	}
	agent := slices.IndexFunc(r.steps, func(s core.ProgressStep) bool { return s.Kind == core.CreateStepAgent })
	if agent < 0 && !st.Runs {
		r.steps = slices.Insert(r.steps, task, r.newStep(core.CreateStepAgent))
		agent, task = task, task+1
	}
	r.answered(at)
	if st.You {
		r.asked = at
	}
	r.stage = st
	if st.Runs {
		if agent >= 0 {
			r.steps[agent].Sub = ""
		}
		r.begin(core.CreateStepTask, at)
		s := &r.steps[task]
		who := r.agentName
		switch {
		case st.Asks != "":
			s.Name = "Waiting for your answer to " + who
			s.Asks = who + " asks " + st.Asks + ". It gets your task once you answer."
		case st.Kept != "":
			s.Name = "Waiting for you to send your task again"
			s.Asks = who + " " + st.Kept + ". Press Send Now in its tab."
		case st.Held && st.Typed:
			s.Name = "Waiting for " + who + " to take your task"
			s.Asks = "bento typed your task, but " + who + " hasn't taken it. It may be asking you something in its tab."
		case st.Typed:
			s.Name, s.Asks, s.Start = "Waiting for "+who+" to take your task", "", at
			s.QuietText = who + " hasn't taken your task in 30 s. Its tab shows what it does."
		case st.Held:
			s.Name = "Waiting for " + who + " to take your task"
			s.Asks = who + " hasn't taken your task yet. It may be asking you something in its tab."
		default:
			s.Name, s.Asks, s.QuietText = r.stepName(core.CreateStepTask, core.StepNow), "", r.newStep(core.CreateStepTask).QuietText
		}
		switch {
		case st.You:
			s.State = core.StepWaitsForYou
		case s.State == core.StepWaitsForYou:
			s.State, s.Start = core.StepNow, at
		}
		return true
	}
	s := &r.steps[agent]
	if s.Start.IsZero() || s.State != core.StepNow || st.For != "" {
		s.Start = at
	}
	s.State, s.End, s.Name, s.Sub = core.StepNow, time.Time{}, r.stepName(s.Kind, core.StepNow), st.Where
	if st.For != "" {
		s.Name = st.Words()
	}
	s.Asks = st.Says
	if st.You {
		s.State = core.StepWaitsForYou
	}
	r.steps[task] = r.newStep(core.CreateStepTask)
	return true
}

func (a *App) followStart(now time.Time, run *createRun) {
	ag, ok := a.State.Agent(run.agent)
	if !ok {
		return
	}
	run.mu.Lock()
	moved := run.follow(now, a.State.TaskStageOf(ag.PaneID))
	run.mu.Unlock()
	if moved {
		a.createChanged(run)
	}
}

func (r *createRun) retype(at time.Time) {
	for i := range r.steps {
		s := &r.steps[i]
		if s.Kind != core.CreateStepAgent && s.Kind != core.CreateStepTask {
			continue
		}
		if s.Kind == core.CreateStepAgent {
			s.State, s.End, s.Name = core.StepDone, at, r.stepName(s.Kind, core.StepDone)
			continue
		}
		r.steps = r.steps[:i]
		break
	}
	r.steps = append(r.steps, r.newStep(core.CreateStepTask))
	r.begin(core.CreateStepTask, at)
	r.answered(at)
	r.stage = core.TaskStage{Runs: true}
}

func (r *createRun) answered(at time.Time) {
	r.waited, r.asked = r.waitedBy(at), time.Time{}
}

func (r *createRun) waitedBy(at time.Time) time.Duration {
	if r.asked.IsZero() {
		return r.waited
	}
	return r.waited + max(at.Sub(r.asked), 0)
}

func (r *createRun) neverStarted(at time.Time, name string) {
	for i := range r.steps {
		if s := &r.steps[i]; s.Kind == core.CreateStepAgent {
			s.State, s.End, s.Name, s.Sub = core.StepFailed, at, name, ""
			r.steps = r.steps[:i+1]
			return
		}
	}
	r.end(at, true, "")
}

func (r *createRun) again() core.NewWorktree {
	return core.NewWorktree{SpaceID: r.space, Branch: r.branch, Base: r.base, PullRequest: r.pr, Remote: r.remote, Repo: r.repo, Head: r.head, HeadRepo: r.headRepo, Tab: r.tab, Prompt: r.prompt, Images: r.images,
		Effort: r.effort, Agent: r.pick, Model: r.model, Parent: r.parent, FromDefault: r.fromDefault, StartFrom: r.startFrom, Background: r.background, NoTab: r.noTab, RemEnv: r.remEnv, Sandbox: r.sandbox, Account: r.account, InFolder: r.noGit, Sheet: r.sheet}
}

func startFromLocal(branch string, lead gitdiff.LocalBase) string {
	if lead.Missing > 0 {
		return fmt.Sprintf("Start from %s · %s not on origin/%s", branch, plural(lead.Own, "commit", "commits"), branch)
	}
	return fmt.Sprintf("Start from %s · %s ahead of origin/%s", branch, plural(lead.Own, "commit", "commits"), branch)
}

const startFetchFor = 30 * time.Second

func (a *App) defaultBase(ctx context.Context, dir string) (base, branch, local string, lead gitdiff.LocalBase) {
	r := a.gitAt(dir)
	branch = worktree.DefaultBranch(r)
	limited, stop := context.WithTimeout(ctx, startFetchFor)
	err := gitdiff.FetchBranch(limited, r, gitdiff.Origin(branch))
	late := limited.Err() != nil && ctx.Err() == nil
	stop()
	switch {
	case err != nil && late:
		local = "origin doesn't answer"
	case err != nil:
		local = originLocal(ctx, r, branch, err)
	}
	if local == "" {
		if lead, _ = gitdiff.ReadLocalBase(ctx, r, branch); lead.Own > 0 {
			return branch, branch, "", lead
		}
		return "origin/" + branch, branch, "", gitdiff.LocalBase{}
	}
	if worktree.BranchExists(r, branch) {
		return branch, branch, local, gitdiff.LocalBase{}
	}
	return "", branch, local, gitdiff.LocalBase{}
}

func originLocal(ctx context.Context, r git.Repo, branch string, err error) string {
	if url, uerr := gitdiff.RemoteURL(ctx, r, "origin"); uerr != nil || url == "" {
		return core.NoRemote
	}
	switch {
	case errors.Is(err, git.ErrNetwork):
		return "origin unreachable"
	case errors.Is(err, git.ErrAuth):
		return "origin refused the sign-in"
	}
	return "origin/" + branch + " did not fetch"
}

func (a *App) fetchPullHead(ctx context.Context, dir, remote string, pr int, words forge.Words) (string, worktree.CreateResult, bool) {
	ref := pullRef(remote, pr)
	op := a.gitAt(dir).Fetch(ctx, remote, git.Refspec{Src: a.headRefAt(dir, remote, pr), Dst: git.Ref(ref), Force: true})
	var out strings.Builder
	for e := range op.Events() {
		if o, ok := e.(git.Output); ok {
			out.WriteString(o.Text + "\n")
		}
	}
	if _, err := op.Wait(); err != nil {
		text := strings.TrimSpace(out.String())
		return "", worktree.CreateResult{Err: errors.New(gitSentence("Could not fetch "+words.PR+" "+words.Ref(pr)+" from "+remote, text, err)), Stop: worktree.StopOther, Output: cmp.Or(text, keptOutput(err))}, false
	}
	return ref, worktree.CreateResult{}, true
}

func pullRef(remote string, n int) string {
	return fmt.Sprintf("refs/remotes/%s/pull/%d", remote, n)
}

func (a *App) createWatch(run *createRun) worktree.CreateWatch {
	return worktree.CreateWatch{
		Line: func(line string) {
			a.createTold(run, func(at time.Time) {
				run.output.WriteString(line + "\n")
				for i := range run.steps {
					if s := &run.steps[i]; s.State == core.StepNow {
						s.Line, s.Spoke = strings.TrimSpace(line), at
					}
				}
			})
		},
		Hook: func(_, name string) {
			run.held.join(hookHold(run.branch, "on-create", run.heldOn))
			a.createTold(run, func(at time.Time) {
				run.hook = name
				run.begin(core.CreateStepHook, at)
			})
		},
	}
}

func (a *App) requestCreate(now time.Time, ev core.WorktreeRequested) {
	sp, ok := a.State.Space(ev.SpaceID)
	if !ok {
		return
	}
	if a.createWaits(now, sp, ev.Branch) {
		return
	}
	if ev.InFolder {
		a.createWith(now, ev, false, "")
		return
	}
	sc := worktreeScript(a.Files, sp, core.ScriptOnCreate)
	actor := a.actor
	a.withScript(now, sp, sc, "Creating "+ev.Branch, "", func(now time.Time, run bool) {
		defer a.acting(actor)()
		a.createWith(now, ev, run, sc.Text)
	})
}

func (a *App) createWaits(now time.Time, sp core.Space, branch string) bool {
	w := a.fileWaits(sp.ID)
	if w == nil {
		return false
	}
	if req, ok := a.State.FirstTab(sp.ID, branch); ok && req.Sheet {
		a.startNotMade(now, req, w.Error()+": nothing starts in "+sp.Name+" until you answer.", core.StartFailure{Why: w.Error()}, false)
		return true
	}
	a.apply(now, core.ForgetFirstTab{SpaceID: sp.ID, Branch: branch})
	if !a.createFailedFor(sp.ID, branch, toolWaits{w}) {
		a.apply(now, fileWaitsNotice(sp, "Could not create worktree "+branch, w))
	}
	return true
}

func (a *App) createWith(now time.Time, ev core.WorktreeRequested, runScript bool, asked string) {
	sp, ok := a.State.Space(ev.SpaceID)
	if !ok {
		return
	}
	settings, err := a.worktreeSettings(sp)
	if err == nil && !ev.InFolder && scriptMoved(settings.OnCreate, asked) {
		a.askAgain(now, sp, "Could not create worktree "+ev.Branch, "on-create", func() { a.requestCreate(now, ev) })
		return
	}
	a.PerfEvent(now, "worktree created", ev.Branch)
	settings.RunScript = runScript && settings.OnCreate == asked
	if err != nil {
		if req, ok := a.State.FirstTab(sp.ID, ev.Branch); ok && req.Sheet {
			a.startNotMade(now, req, settingsUnread(err), core.StartFailure{Why: settingsUnreadWhy, Said: errWords(err)}, true)
		} else {
			a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not create worktree " + ev.Branch, Body: settingsUnread(err), SpacePath: sp.Path}})
		}
		a.createFailed(cmp.Or(a.actor, analytics.Bento), ev.SpaceID, ev.Branch, analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Worktrees.CreateFailed.Other++ }))
		return
	}
	run := &createRun{
		space: sp.ID, spaceName: sp.Name, main: ev.MainID, dir: expandHome(a.Files, sp.Path), branch: ev.Branch, base: ev.Base,
		settings: settings, started: now, pr: ev.PullRequest, remote: ev.Remote, repo: ev.Repo, head: ev.Head, headRepo: ev.HeadRepo, words: a.spaceWords(sp.ID), asIs: ev.Existing,
		tab: ev.Tab, prompt: ev.Prompt, images: ev.Images, effort: ev.Effort, pick: ev.Agent, model: ev.Model, sandbox: ev.Sandbox, account: ev.Account, parent: ev.Parent, fromDefault: ev.FromDefault, startFrom: ev.StartFrom,
		background: ev.Background, noTab: ev.NoTab, moves: ev.Moves, moveOf: ev.MoveOf, remEnv: ev.RemEnv, noGit: ev.InFolder, sheet: ev.Sheet, actor: cmp.Or(a.actor, analytics.Bento),
		noTerminal: a.State.PlaceIn(ev.RemEnv).TaskTerminalWhy(),
	}
	if run.remEnv != "" && run.fromDefault {
		run.base = ""
	}
	cfg, _ := a.agentConfig(sp)
	run.agentName = cmp.Or(ev.Agent, a.State.AgentTypeOf(cfg.Command).Name())
	run.fromWorktree, run.fromTab = a.inFront()
	kinds := []string{core.CreateStepAdd, core.CreateStepAgent}
	if run.noTab {
		kinds = kinds[:1]
	}
	if run.pr > 0 || run.fromDefault {
		kinds = slices.Insert(kinds, 0, core.CreateStepFetch)
	}
	if run.prompt != "" && run.tab != core.PaneShell && !run.noTab {
		kinds = append(kinds, core.CreateStepTask)
	}
	if settings.OnCreate != "" && settings.RunScript {
		run.hook = worktree.ScriptName(settings.OnCreate)
		kinds = slices.Insert(kinds, slices.Index(kinds, core.CreateStepAdd)+1, core.CreateStepHook)
	}
	for _, k := range kinds {
		run.steps = append(run.steps, run.newStep(k))
	}
	if a.creations.running == nil {
		a.creations.running = map[string]*createRun{}
	}
	a.creations.running[createKey(sp.ID, ev.Branch)] = run
	a.apply(now, core.AddNotice{Notice: core.Notice{Kind: core.CreateKind, SpaceID: sp.ID, Branch: ev.Branch, Info: true, MoveOf: run.moveOf, Start: run.opensWith(sp),
		Progress: &core.NoticeProgress{Running: true, Started: now}}})
	run.notice = a.State.Notices[len(a.State.Notices)-1].ID
	if run.fronts(a.State) {
		run.fronted = a.applyOne(now, core.FrontCreate{Notice: run.notice}) == nil
	}
	if ev.InFolder {
		a.createInFolder(now, run)
		return
	}
	a.createAdd(run)
}

func (r *createRun) fronts(s *core.State) bool {
	return r.actor == analytics.You && !r.background && !r.noTab && !r.moves && r.moveOf == "" && !s.Overview.Open
}

func (r *createRun) opensWith(sp core.Space) *core.CreateStart {
	start := &core.CreateStart{Agent: r.agentName, Shell: r.tab == core.PaneShell, Sandbox: sp.Sandbox.Type, RemEnv: r.remEnv}
	if r.sandbox != nil {
		start.Sandbox = *r.sandbox
	}
	if r.remEnv != "" {
		start.Sandbox = core.SandboxDocker
	}
	return start
}

func (a *App) createTold(run *createRun, change func(at time.Time)) {
	run.mu.Lock()
	change(a.now())
	post := !run.posted
	run.posted = true
	run.mu.Unlock()
	if post {
		a.post(func() { a.createChanged(run) })
	}
}

func (a *App) createAdd(run *createRun) {
	ctx, cancel := context.WithCancel(context.Background())
	run.cancel = cancel
	first := core.CreateStepAdd
	if run.pr > 0 || run.fromDefault {
		first = core.CreateStepFetch
	}
	run.mu.Lock()
	run.begin(first, a.now())
	run.mu.Unlock()
	a.createChanged(run)
	run.held = a.quitHold(core.ID("create:" + string(run.space) + "/" + run.branch))
	run.heldOn = a.State.PlaceName(run.remEnv)
	if run.remEnv != "" {
		a.createOnRemEnv(ctx, run)
		return
	}
	tool, dir := a.Worktrees, run.dir
	opts := worktree.CreateOptions{Branch: run.branch, Base: run.base, Settings: run.settings}
	pr, remote, fromDefault, words := run.pr, run.remote, run.fromDefault, run.words
	remEnvParent, fromRemEnv := a.parentOnRemEnv(run)
	if run.startFrom != "" && !fromRemEnv && remEnvParent.Branch != "" {
		opts.Base = remEnvParent.Branch
	}
	head, sameRepo := run.head, core.PRSource{Repo: run.repo, HeadRepo: run.headRepo}.SameRepo()
	held, hold := run.held, createHold(run.branch, run.heldOn)
	fresh := run.pr == 0 && run.startFrom == "" && !run.noTab && !run.moves && run.moveOf == ""
	a.background(func() {
		defer held.panics()
		held.join(hold)
		if fresh && worktree.NoCommits(a.gitAt(dir)) {
			a.post(func() {
				cancel()
				run.cancel = nil
				a.createInFolder(a.now(), run)
			})
			return
		}
		if fromDefault {
			base, branch, local, lead := a.defaultBase(ctx, dir)
			if ctx.Err() != nil {
				a.post(func() {
					cancel()
					run.cancel = nil
					a.createEnded(a.now(), run, worktree.CreateResult{Stop: worktree.StopCancelled})
				})
				return
			}
			opts.Base = base
			a.setOriginLocal(run.space, local)
			a.createTold(run, func(at time.Time) {
				run.defaultBranch, run.local, run.lead, run.startAt = branch, local, lead, base
				for i := range run.steps {
					if s := &run.steps[i]; s.Kind == core.CreateStepFetch {
						s.Sub = local
					}
				}
				run.begin(core.CreateStepAdd, at)
			})
		}
		if pr > 0 {
			ref, res, ok := a.fetchPullHead(ctx, dir, remote, pr, words)
			if !ok {
				a.post(func() {
					cancel()
					run.cancel = nil
					a.createEnded(a.now(), run, res)
				})
				return
			}
			opts.Base = ref
			if head != "" && sameRepo {
				limited, stop := context.WithTimeout(ctx, startFetchFor)
				if gitdiff.FetchBranch(limited, a.gitAt(dir), gitdiff.Target{Remote: remote, Branch: head}) == nil {
					opts.Upstream = worktree.Upstream{Remote: remote, Branch: head}
				}
				stop()
			}
			a.createTold(run, func(at time.Time) {
				run.startAt = ref
				run.begin(core.CreateStepAdd, at)
			})
		}
		if fromRemEnv {
			ref, err := a.bringParentToMac(ctx, remEnvParent, dir, opts.Branch)
			if err != nil {
				res := worktree.CreateResult{Err: err, Stop: worktree.StopOther, Output: err.Error()}
				a.post(func() {
					cancel()
					run.cancel = nil
					a.createEnded(a.now(), run, res)
				})
				return
			}
			opts.Base = ref
			defer a.dropMacRef(dir, ref)
		}
		opts.Existing = a.branchThere(dir, opts.Branch) || run.asIs && worktree.RemoteWithBranch(a.gitAt(dir), opts.Branch) != ""
		if why := branchThereRefused(run, opts.Existing); why != "" {
			a.post(func() {
				cancel()
				run.cancel = nil
				a.createEnded(a.now(), run, worktree.CreateResult{Err: analytics.NewFailure(why, func(u *reportpb.Usage) { u.Worktrees.CreateFailed.BranchExists++ }), Stop: worktree.StopOther, Output: why})
			})
			return
		}
		if res, found := a.movePlace(ctx, run, dir, &opts); found {
			a.post(func() {
				cancel()
				run.cancel, run.existing, run.madeIn = nil, true, dir
				a.createEnded(a.now(), run, res)
			})
			return
		}
		place, err := worktree.Place(opts.Settings.Home, dir, opts.Settings.Path, opts.Branch)
		if _, serr := a.Files.Stat(place); err != nil || !errors.Is(serr, fs.ErrNotExist) {
			place = ""
		}
		var res worktree.CreateResult
		a.changeCheckout([]string{opts.Path, place}, func() { res = tool.Create(ctx, dir, opts, a.createWatch(run)) })
		made, real := res.Path, ""
		if made == "" {
			made = place
		}
		if made != "" {
			real, _ = a.Files.EvalSymlinks(made)
		}
		a.post(func() {
			cancel()
			run.cancel, run.existing, run.madeIn, run.place, run.real = nil, opts.Existing, dir, place, real
			a.createEnded(a.now(), run, res)
		})
	})
}

func (a *App) createChanged(run *createRun) {
	n, ok := a.notice(run.notice)
	if !ok || n.Progress == nil || !n.Progress.Running {
		return
	}
	run.mu.Lock()
	run.posted = false
	n.Title = "Creating " + run.branch
	if run.inFolder {
		n.Title = "Starting " + run.agentName + " in " + run.spaceName
	}
	p := &core.NoticeProgress{Running: true, Agent: run.agent, Started: run.started, Opened: n.Progress.Opened, Output: run.output.String(), Steps: slices.Clone(run.steps)}
	p.Waited = run.waitedBy(a.now())
	for _, s := range run.steps {
		if s.UnderWay() {
			p.Line = s.Name
		}
	}
	n.Actions = nil
	if ag, ok := a.State.Agent(run.agent); ok && run.stage.SignIn {
		n.Actions = []core.NoticeAction{{Label: "Sign In…", Cmd: core.SignInForStart{PaneID: ag.PaneID}}}
	}
	if !run.cancelled && run.made == "" {
		p.Cancel = core.CancelCreate{SpaceID: run.space, Branch: run.branch}
	}
	run.mu.Unlock()
	if run.made != "" {
		n.Open, n.OpenLabel = core.OpenWorktree{ID: run.made}, "Open"
		if ag, ok := a.State.Agent(run.agent); ok && run.stage.Runs && run.stage.You {
			n.Open, n.OpenLabel = core.FocusAgent{ID: ag.ID}, "Open "+run.agentName
		}
	}
	n.Progress = p
	a.apply(a.now(), core.UpdateNotice{Notice: n})
	a.createToldMove(run, false)
}

func (a *App) createToldMove(run *createRun, made bool) {
	if run.moveOf == "" {
		return
	}
	c := core.ContinueMaking{PaneID: run.moveOf, Made: made}
	run.mu.Lock()
	c.Total = len(run.steps)
	for _, s := range run.steps {
		switch s.State {
		case core.StepDone:
			c.Done++
		case core.StepNow, core.StepWaitsForYou:
			c.Detail, c.Output = s.Name, strings.TrimSpace(s.Line)
		}
	}
	run.mu.Unlock()
	if c.Output == c.Detail {
		c.Output = ""
	}
	_ = a.Dispatch(a.now(), c)
}

func (a *App) createEnded(now time.Time, run *createRun, res worktree.CreateResult) {
	delete(a.creations.running, createKey(run.space, run.branch))
	stopped := run.toTerminal || run.cancelled || res.Stop == worktree.StopCancelled
	if run.held != nil {
		if stopped {
			run.held.leaveNow("")
		} else {
			run.held.leaveErr(res.Err)
		}
	}
	if _, ok := a.takenIn(run, res.Path); ok && stopped {
		a.createStopped(now, run, res)
		return
	}
	switch {
	case run.toTerminal:
		_ = a.Dispatch(now, core.DismissNotice{ID: run.notice})
		a.dropCreation(run, res.Path, func() {
			a.createInTask(a.now(), core.CreateInTerminalRequested{SpaceID: run.space, MainID: run.main, Branch: run.branch, Base: cmp.Or(run.startAt, run.base)})
		})
		return
	case run.cancelled || res.Stop == worktree.StopCancelled:
		a.createStopped(now, run, res)
		return
	}
	var wt core.ID
	if res.Path != "" {
		base := ""
		if run.fromDefault {
			base = run.defaultBranch
		}
		wt = a.adoptWorktree(now, run.space, run.branch, res.Path, base)
	}
	if res.Err == nil && wt == "" {
		res = worktree.CreateResult{Err: errors.New("the worktree was not found"), Stop: worktree.StopOther}
	}
	if res.Err != nil {
		n := run.failed(res, wt, a.State.PlaceName(run.remEnv))
		if wt == "" {
			a.setAsideHolds(&n, run.space, run.remEnv, run.branch, gitAnswer(res))
		}
		if wt == "" {
			n.Body += a.giveBackStart(now, a.startOfRun(run), a.runFailure(now, run, res))
		}
		a.createDone(now, run, n)
		a.createFailed(run.actor, run.space, run.branch, createdWhy(run.branch, wt != "", res))
		return
	}
	if byTool(run.actor) {
		a.Analytics.CountBy(run.actor, func(u *reportpb.Usage) { u.Worktrees.CreatedFrom.ToolCall++ })
	}
	switch {
	case run.remEnv == "":
		a.Analytics.Took(now.Sub(run.started), func(t *reportpb.Timings) *reportpb.Spread { return t.WorktreeCreate })
	case run.sentFromMac:
		a.Analytics.Took(now.Sub(run.started), func(t *reportpb.Timings) *reportpb.Spread { return t.WorktreeCreateOnRemoteEnvironment })
		a.Analytics.CountBy(run.actor, func(u *reportpb.Usage) { u.RemoteEnvironments.WorktreeCreated.RepositorySentFromMac++ })
	default:
		a.Analytics.Took(now.Sub(run.started), func(t *reportpb.Timings) *reportpb.Spread { return t.WorktreeCreateOnRemoteEnvironment })
		a.Analytics.CountBy(run.actor, func(u *reportpb.Usage) { u.RemoteEnvironments.WorktreeCreated.ClonedThere++ })
	}
	if run.noTab {
		run.made, run.background = wt, true
		run.mu.Lock()
		run.end(now, false, "")
		run.mu.Unlock()
		a.createToldMove(run, true)
		a.createDone(now, run, run.madeNotice(now, ""))
		a.worktreeMadeAs(run.space, run.branch, wt, !run.existing)
		return
	}
	a.openMade(now, run, wt)
}

func (a *App) createInFolder(now time.Time, run *createRun) {
	delete(a.creations.running, createKey(run.space, run.branch))
	if run.held != nil {
		run.held.leaveNow("")
	}
	if run.cancelled || run.toTerminal {
		a.createStopped(now, run, worktree.CreateResult{Stop: worktree.StopCancelled})
		return
	}
	run.inFolder, run.existing = true, true
	run.mu.Lock()
	run.steps = slices.DeleteFunc(run.steps, func(s core.ProgressStep) bool {
		return s.Kind != core.CreateStepAgent && s.Kind != core.CreateStepTask
	})
	run.mu.Unlock()
	if main, ok := a.State.Worktree(run.main); ok {
		from, to := createKey(run.space, run.branch), createKey(run.space, main.Branch)
		if pw, waits := a.conc.worktrees[from]; waits && pw.made == nil && from != to {
			if _, taken := a.conc.worktrees[to]; !taken {
				delete(a.conc.worktrees, from)
				a.pendTask(to, pw)
			}
		}
	}
	a.openMade(now, run, run.main)
}

func (a *App) openMade(now time.Time, run *createRun, wt core.ID) {
	run.mu.Lock()
	run.begin(core.CreateStepAgent, now)
	run.mu.Unlock()
	agents := len(a.State.Agents)
	listed := false
	if f := a.State.CreateFront; f != nil && f.Notice == run.notice {
		listed = true
	}
	a.apply(now, core.OpenFirstTab{WorktreeID: wt, Branch: run.branch, Background: true})
	a.worktreeMadeAs(run.space, run.branch, wt, !run.existing)
	run.made = wt
	if run.fronted && !run.inFolder {
		a.carryCreate(now, run, wt)
	}
	if wtNow, tabNow := a.inFront(); !run.background && (listed || !run.fronted && wtNow == run.fromWorktree && tabNow == run.fromTab) {
		a.apply(now, core.OpenWorktree{ID: wt})
		run.background = false
	} else {
		run.background = true
	}
	if item, ag, ok := a.taskItem(agents, wt, run.prompt); ok {
		run.agent = ag
		if a.creations.typing == nil {
			a.creations.typing = map[core.ID]*createRun{}
		}
		a.creations.typing[item] = run
		a.createChanged(run)
		a.followStart(now, run)
		return
	}
	run.mu.Lock()
	run.end(now, false, "")
	run.mu.Unlock()
	a.createMade(now, run, "")
}

func (a *App) carryCreate(now time.Time, run *createRun, wt core.ID) {
	made, ok := a.State.Worktree(wt)
	if !ok || run.tab == core.PaneShell || len(made.Tabs) == 0 || len(made.Tabs[0].Panes) == 0 || made.Tabs[0].Panes[0].Kind != core.PaneAgent {
		return
	}
	c := core.PaneCreation{Began: run.started}
	run.mu.Lock()
	for _, s := range run.steps {
		if s.State == core.StepDone {
			c.Steps = append(c.Steps, core.StartStep{Name: s.Name, State: core.StepDone, Began: s.Start, Took: s.End.Sub(s.Start)})
		}
		if s.Kind == core.CreateStepTask {
			c.Task = run.stepName(core.CreateStepTask, core.StepTodo)
		}
	}
	run.mu.Unlock()
	a.apply(now, core.CarryCreate{PaneID: made.Tabs[0].Panes[0].ID, Creation: c})
}

func (a *App) createMade(now time.Time, run *createRun, body string) {
	if run.fronted && !run.background && a.State.ActiveWorktreeID == run.made {
		_ = a.Dispatch(now, core.DismissNotice{ID: run.notice})
		return
	}
	a.createDone(now, run, run.madeNotice(now, body))
}

func (r *createRun) madeNotice(now time.Time, body string) core.Notice {
	done := core.Notice{Title: "Created " + r.branch, Body: body, Info: true, Until: now.Add(DoneCreateFor)}
	if r.inFolder {
		done.Title = "Started " + r.agentName + " in " + r.spaceName
		if !r.sheet {
			done.Body = strings.TrimSpace(core.NoCommitsYet(r.spaceName) + " " + body)
		}
	}
	if r.background {
		done.Open, done.OpenLabel = core.OpenWorktree{ID: r.made}, "Open"
	}
	return done
}

func (r *createRun) untypedNotice(now time.Time, there bool) core.Notice {
	if there {
		return r.madeNotice(now, "")
	}
	return r.madeNotice(now, "Its tab closed before "+r.agentName+" took your task. The words wait in New Worktree.")
}

func (a *App) taskItem(agents int, wt core.ID, prompt string) (item, ag core.ID, ok bool) {
	if prompt == "" || len(a.State.Agents) <= agents {
		return "", "", false
	}
	last := a.State.Agents[len(a.State.Agents)-1]
	if last.WorktreeID != wt {
		return "", "", false
	}
	for _, it := range last.Outbox {
		if it.Text == prompt {
			return it.ID, last.ID, true
		}
	}
	return "", "", false
}

func (a *App) taskTyped(now time.Time, cmd core.Command) {
	delivered, _ := cmd.(core.OutboxDelivered)
	for item, run := range a.creations.typing {
		ag, ok := a.State.Agent(run.agent)
		waiting := ok && slices.ContainsFunc(ag.Outbox, func(it core.OutboxItem) bool { return it.ID == item })
		if waiting {
			why, gone := a.State.AgentGone(&ag)
			again, asked := cmd.(core.StartTaskAgain)
			switch {
			case run.stopped && asked && again.PaneID == ag.PaneID:
				run.trying = true
				a.taskAgain(now, run)
			case !gone:
				run.trying = false
				if run.stopped {
					a.taskAgain(now, run)
				}
				a.followStart(now, run)
			case run.trying && !tellsOfStart(cmd, ag.PaneID):
			case !run.stopped:
				run.stopped, run.trying = true, false
				a.taskStopped(now, run, &ag, why, cmd, a.State.StoppedStartSays(&ag))
			}
			continue
		}
		delete(a.creations.typing, item)
		typed := delivered.AgentID == run.agent && slices.Contains(delivered.ItemIDs, item)
		if run.stopped {
			run.stopped = false
			run.mu.Lock()
			run.retype(now)
			run.mu.Unlock()
		}
		if sp, _ := a.State.Space(run.space); !ok && sp.CancelledStart != nil && sp.CancelledStart.Branch == run.branch {
			_ = a.Dispatch(now, core.DismissNotice{ID: run.notice})
			continue
		}
		run.mu.Lock()
		if !typed && !run.stage.Runs {
			run.neverStarted(now, run.agentName+" didn't start")
		} else {
			run.begin(core.CreateStepTask, now)
			run.end(now, !typed, "")
		}
		run.mu.Unlock()
		if !typed {
			n := run.untypedNotice(now, ok)
			if sp, _ := a.State.Space(run.space); !ok && sp.DraftHolds(run.prompt) {
				_ = a.Dispatch(now, core.DismissNotice{ID: run.notice})
				continue
			}
			if !ok {
				_ = a.Dispatch(now, core.GiveBackStart{Start: core.NewWorktree{SpaceID: run.space, Branch: run.branch, Prompt: run.prompt, Images: run.images}})
			}
			a.createDone(now, run, n)
			continue
		}
		a.createMade(now, run, agentName(ag)+" has your task and is working on it.")
		if a.creations.given == nil {
			a.creations.given = map[core.ID]*createRun{}
		}
		a.creations.given[run.agent] = run
	}
	for id, run := range a.creations.given {
		n, said := a.notice(run.notice)
		if !said {
			n, said = a.State.BackgroundBubble(id)
		}
		ag, ok := a.State.Agent(id)
		if !ok || !said && !run.stopped {
			delete(a.creations.given, id)
			continue
		}
		if i := slices.IndexFunc(ag.Outbox, func(it core.OutboxItem) bool { return it.FirstTask }); i >= 0 {
			delete(a.creations.given, id)
			run.trying = true
			a.creations.typing[ag.Outbox[i].ID] = run
			a.taskAgain(now, run)
			continue
		}
		switch why, gone := a.State.AgentGone(&ag); {
		case !gone && run.stopped:
			delete(a.creations.given, id)
			_ = a.Dispatch(now, core.DismissNotice{ID: run.notice})
		case !gone || !n.Info && n.Suggestion == "" || run.stopped:
		case !ag.ResultAt.IsZero() && ag.Status != core.Interrupted:
			delete(a.creations.given, id)
			_ = a.Dispatch(now, core.DismissNotice{ID: run.notice})
		default:
			run.stopped = true
			a.taskStopped(now, run, &ag, why, cmd, "It had your task. "+a.againLabel(&ag)+" starts it and goes on with the task.")
		}
	}
	for _, runs := range []map[core.ID]*createRun{a.creations.typing, a.creations.given} {
		for _, run := range runs {
			ag, _ := a.State.Agent(run.agent)
			if _, said := a.notice(run.notice); said && run.stopped && a.paneOnScreen(ag.PaneID) {
				_ = a.Dispatch(now, core.DismissNotice{ID: run.notice})
			}
		}
	}
}

func tellsOfStart(cmd core.Command, pane core.ID) bool {
	switch c := cmd.(type) {
	case core.SetPaneStart:
		return c.PaneID == pane
	case core.SetPaneSandbox:
		return c.PaneID == pane
	case core.ProgramExited:
		return c.PaneID == pane
	case core.SetPaneRemEnvLink:
		return c.PaneID == pane
	}
	return false
}

func (a *App) taskStopped(now time.Time, run *createRun, ag *core.Agent, why core.DidntStart, cmd core.Command, kept string) {
	if x, ok := cmd.(core.ProgramExited); ok && ag.Exited && x.PaneID == ag.PaneID {
		why = core.DidntStart{Head: core.ExitWords(core.AgentKindOfName(ag.Name).Name(), x.Code)}
		if ag.QuitFirst() {
			if x.Code > 0 {
				why.Said = why.Head
			}
			why.Head = core.QuitFirstWords(ag)
		} else if words := a.State.KeptWords(ag); words != "" {
			why.Head = core.AgentKindOfName(ag.Name).Name() + " " + words
		}
	}
	body := kept
	for _, part := range []string{why.Said, why.Why} {
		if part != "" {
			body = fullStop(part) + " " + body
		}
	}
	run.mu.Lock()
	if ag.Exited {
		run.begin(core.CreateStepTask, now)
		run.end(now, true, "")
	} else {
		run.neverStarted(now, why.Head)
	}
	run.mu.Unlock()
	n := core.Notice{Title: why.Head, Body: body, Open: core.OpenWorktree{ID: run.made}, OpenLabel: "Open",
		Actions: []core.NoticeAction{{Label: a.againLabel(ag), Cmd: core.StartTaskAgain{PaneID: ag.PaneID, Prompt: run.prompt}}}}
	if bubble, ok := a.State.BackgroundBubble(ag.ID); ok {
		_ = a.Dispatch(now, core.DismissNotice{ID: bubble.ID})
	}
	a.sayRun(now, run, n)
	a.createDone(now, run, n)
}

func (a *App) againLabel(ag *core.Agent) string {
	_, _, p, _ := a.State.Pane(ag.PaneID)
	return core.AgainLabel(p)
}

func (a *App) sayRun(now time.Time, run *createRun, n core.Notice) {
	n.ID, n.Kind, n.SpaceID, n.Branch = run.notice, core.CreateKind, run.space, run.branch
	if _, ok := a.notice(run.notice); ok {
		a.apply(now, core.UpdateNotice{Notice: n})
		return
	}
	n.ID = ""
	a.apply(now, core.AddNotice{Notice: n})
	run.notice = a.State.Notices[len(a.State.Notices)-1].ID
}

func (a *App) taskAgain(now time.Time, run *createRun) {
	run.stopped = false
	run.mu.Lock()
	run.retype(now)
	run.mu.Unlock()
	old, _ := a.notice(run.notice)
	a.sayRun(now, run, core.Notice{Info: true, Start: old.Start, Progress: &core.NoticeProgress{Running: true, Started: run.started}})
	a.createChanged(run)
}

func (a *App) inFront() (wt, tab core.ID) {
	t, _ := a.State.ActiveTab()
	return a.State.ActiveWorktreeID, t.ID
}

func (a *App) createDone(now time.Time, run *createRun, done core.Notice) {
	if _, ok := a.notice(run.notice); !ok {
		return
	}
	if run.moveOf != "" {
		_ = a.Dispatch(now, core.DismissNotice{ID: run.notice})
		return
	}
	if n, ok := a.notice(run.notice); ok {
		done.Start = n.Start
	}
	run.mu.Lock()
	done.ID, done.Kind, done.SpaceID, done.Branch = run.notice, core.CreateKind, run.space, run.branch
	if done.Progress == nil {
		done.Progress = &core.NoticeProgress{}
	}
	done.Progress.Output, done.Progress.Steps = run.output.String(), slices.Clone(run.steps)
	done.Progress.Started, done.Progress.Ended, done.Progress.Waited = run.started, now, run.waitedBy(now)
	run.mu.Unlock()
	a.apply(now, core.UpdateNotice{Notice: done})
}

func (r *createRun) failed(res worktree.CreateResult, wt core.ID, place string) core.Notice {
	r.mu.Lock()
	r.end(time.Now(), true, r.failedAs)
	update := r.updateOn
	if res.Output == "" && res.Err != nil && r.failedWhy == "" {
		r.output.WriteString(res.Err.Error() + "\n")
	}
	output := r.output.String()
	r.mu.Unlock()
	show := core.NoticeAction{Label: "Open Output in a Tab", Cmd: core.OpenOutputTab{WorktreeID: r.main, Name: "Create " + r.branch, Text: output}, Plain: true}
	n := core.Notice{Title: "Could not create " + r.branch, Body: strings.TrimSpace(r.failedWhy + " Nothing was created."), Progress: &core.NoticeProgress{Opened: true}}
	if wt == "" {
		show.InDots = true
		edit := core.NoticeAction{Label: core.EditAndRetryLabel, Cmd: core.EditNewWorktree{SpaceID: r.space, Branch: r.branch}}
		n.Retry, n.RetryBeside, n.Actions = r.again(), true, []core.NoticeAction{edit, show}
		if update != "" {
			edit.Plain = true
			n.RetryBeside = false
			n.Actions = []core.NoticeAction{{Label: "Update Server", Cmd: core.UpdateRemEnv{ID: update}}, edit, show}
		}
		return n
	}
	n.Title = "Could not finish creating " + r.branch
	n.Body = fmt.Sprintf("The worktree is there, without %s: %s failed.", r.agentName, r.hook)
	show.Plain, show.Quiet = false, true
	remove := core.NoticeAction{Label: "Remove the Worktree", Cmd: core.AskRemoveWorktree{WorktreeID: wt, Called: r.branch + " on " + place}, Plain: true}
	if r.noTab {
		n.Actions = []core.NoticeAction{remove, show}
		return n
	}
	n.Actions = []core.NoticeAction{
		{Label: "Start " + r.agentName + " Anyway", Cmd: core.NewTab{WorktreeID: wt, Kind: core.PaneAgent, Agent: r.pick, Prompt: r.prompt, Images: r.images, Effort: r.effort, Model: r.model, Sandbox: r.sandbox}},
		remove,
		show,
	}
	return n
}

func (a *App) branchThere(dir, branch string) bool {
	return worktree.BranchExists(a.gitAt(dir), branch)
}

func branchThereRefused(run *createRun, there bool) string {
	if !there || !run.noTab || run.moves {
		return ""
	}
	return fmt.Sprintf("there is a branch %s already: a conversation goes on in a new branch made from its agent's", run.branch)
}

func (a *App) setAsideHolds(n *core.Notice, space, remEnv core.ID, branch, said string) {
	for _, f := range a.State.SetAside {
		if f.SpaceID != space || f.RemEnv != remEnv || f.Branch != branch || f.Ended || f.Trash == "" {
			continue
		}
		if !namesRegistration(said, f) {
			continue
		}
		n.Body = "The old folder of " + branch + " that a move set aside holds git's registration of it: it is in bento's trash on " +
			a.State.PlaceName(remEnv) + ", at " + core.PlacePath(f.Trash) + ". Restore brings it back to " + core.PlacePath(f.Path) + "."
		n.Actions = append([]core.NoticeAction{{Label: "Restore", Cmd: core.RestoreSetAside{ID: f.ID}}}, n.Actions...)
		return
	}
	at := usedAt(said)
	if at == "" {
		return
	}
	sp, ok := a.State.Space(space)
	if !ok {
		return
	}
	for _, w := range sp.Worktrees {
		if w.RemEnv == remEnv && w.Branch == branch && (w.Path == at || core.PlacePath(w.Path) == at) {
			n.Body += " " + w.DisplayName() + " on " + a.State.PlaceName(remEnv) + " has it checked out."
			n.Open, n.OpenLabel = core.OpenWorktree{ID: w.ID}, "Show Worktree"
			return
		}
	}
}

func namesRegistration(said string, f core.SetAsideFolder) bool {
	if strings.Contains(said, string(filepath.Separator)+filepath.Base(f.Trash)) {
		return true
	}
	for _, p := range []string{core.PlacePath(f.Path), strings.TrimPrefix(core.PlacePath(f.Path), "/private")} {
		if p != "" && strings.Contains(said, "'"+p+"' is a missing but") {
			return true
		}
	}
	return false
}

func gitAnswer(res worktree.CreateResult) string {
	said := res.Output
	if res.Err != nil {
		said += "\n" + res.Err.Error()
	}
	return said
}

func usedAt(said string) string {
	const mark = "already used by worktree at '"
	_, rest, ok := strings.Cut(said, mark)
	if !ok {
		return ""
	}
	path, _, ok := strings.Cut(rest, "'")
	if !ok {
		return ""
	}
	return path
}

func createdWhy(branch string, made bool, res worktree.CreateResult) error {
	why := gitSentence("Could not create the worktree "+branch, res.Output, res.Err)
	facts := ""
	if made && res.Stop == worktree.StopHook {
		why = "The worktree " + branch + " is made; " + scriptFailed("its on-create script", res.Err, res.Output)
		facts = "the worktree " + branch + " is there and can be worked in; only its on-create script failed"
	}
	return stepError{err: createFailure(errors.New(why), res), output: res.Output, facts: facts}
}

func (a *App) takenIn(run *createRun, path string) (core.Worktree, bool) {
	if path == "" {
		path = run.place
	}
	sp, ok := a.State.Space(run.space)
	if !ok {
		return core.Worktree{}, false
	}
	for i, wt := range sp.Worktrees {
		if i == 0 {
			continue
		}
		at := expandHome(a.Files, wt.Path)
		if path != "" && at == path || run.real != "" && at == run.real || wt.Branch == run.branch && wt.RemEnv == run.remEnv {
			return wt, true
		}
	}
	return core.Worktree{}, false
}

type stoppedLook struct {
	listed, folder, branch bool
	at                     string
}

func (l stoppedLook) left() bool { return l.listed || l.folder || l.branch }

func (a *App) createStopped(now time.Time, run *createRun, res worktree.CreateResult) {
	run.mu.Lock()
	run.end(now, true, "Cancelled")
	run.mu.Unlock()
	path := cmp.Or(res.Path, run.place)
	if wt, ok := a.takenIn(run, res.Path); ok {
		a.createLeft(now, run, wt.Path, stoppedLook{listed: true})
		return
	}
	if run.madeIn == "" {
		a.createLeft(now, run, path, stoppedLook{})
		return
	}
	dir, real, branch, existing, free := run.madeIn, run.real, run.branch, run.existing, run.place != ""
	a.background(func() {
		look := a.lookStopped(context.Background(), dir, path, real, branch, existing, free)
		a.post(func() { a.createLeft(a.now(), run, path, look) })
	})
}

func (a *App) lookStopped(ctx context.Context, dir, path, real, branch string, existing, free bool) stoppedLook {
	var look stoppedLook
	if path != "" {
		a.forgetRepo(dir)
		if list, err := a.gitAt(dir).List(ctx); err == nil {
			for _, w := range list {
				if !w.Main && (a.samePlaceAs(path, w.Path) || real != "" && a.samePlaceAs(real, w.Path)) {
					look.listed, look.at = true, w.Path
					break
				}
			}
		}
		if !look.listed && free {
			_, err := a.Files.Lstat(path)
			look.folder = err == nil
		}
	}
	look.branch = !existing && a.branchThere(dir, branch)
	return look
}

func (a *App) freeAt(path string) bool {
	_, err := a.Files.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}

func (a *App) createLeft(now time.Time, run *createRun, path string, look stoppedLook) {
	place := a.State.PlaceName(run.remEnv)
	space := run.spaceName
	n := core.Notice{Title: "Creation cancelled", Body: "Nothing was created.", Retry: run.again()}
	left := ""
	switch {
	case look.listed:
		wt, ok := a.takenIn(run, path)
		if !ok {
			base := ""
			if run.fromDefault {
				base = run.defaultBranch
			}
			if id := a.adoptWorktree(now, run.space, run.branch, listedPath(listPlace{remEnv: run.remEnv}, cmp.Or(look.at, path)), base); id != "" {
				wt, ok = a.State.Worktree(id)
			}
		}
		if ok {
			path = wt.Path
		}
		n = core.Notice{
			Title: fmt.Sprintf("bento left %s on %s", run.branch, place),
			Body:  "It is at " + core.PlacePath(path) + ".",
		}
		if ok {
			n.Actions = []core.NoticeAction{{Label: "Remove Worktree…", Cmd: core.AskRemoveWorktree{WorktreeID: wt.ID, Called: run.branch + " on " + place}, Plain: true}}
		}
		left = "the worktree " + run.branch + " stays at " + core.PlacePath(path)
	case look.folder:
		n = core.Notice{
			Title: fmt.Sprintf("bento left a folder at %s on %s", core.PlacePath(path), place),
			Body:  fmt.Sprintf("git was stopped before it finished the worktree %s, so no worktree is listed for it. bento removes no folder by itself.", run.branch),
		}
		left = "a folder stays at " + core.PlacePath(path)
	case look.branch:
		n.Body = "No worktree was made."
		left = "its branch " + run.branch + " stays"
	}
	if look.branch && !look.listed {
		n.Body += fmt.Sprintf(" Its branch %s stays in %s.", run.branch, space)
		if look.folder {
			left += "; its branch " + run.branch + " stays"
		}
	}
	if !run.reopened {
		n.Body += a.giveBackStart(now, a.startOfRun(run), nil)
	}
	a.apply(now, core.ForgetFirstTab{SpaceID: run.space, Branch: run.branch})
	if look.left() {
		a.logRemoval(RemoveLogEntry{Kind: "as made", Worktree: run.branch, Tool: "git", Place: place, Path: core.PlacePath(path),
			Who: "bento", Look: "the user stopped its creation", Outcome: "stays"})
	}
	if run.moveOf != "" && look.left() {
		a.apply(now, core.AddNotice{Notice: n})
	}
	a.createDone(now, run, n)
	a.createFailedFor(run.space, run.branch, creationCancelled{left: left})
}

func (a *App) dropCreation(run *createRun, path string, then func()) {
	dir, branch, existing := run.madeIn, run.branch, run.existing
	if path == "" {
		path = run.place
	}
	if path == "" || dir == "" {
		if then != nil {
			a.post(then)
		}
		return
	}
	a.dropAsMade(dir, path, branch, !existing, a.State.PlaceName(run.remEnv), func(bool) {
		if then != nil {
			then()
		}
	})
}

func (a *App) cancelCreate(ev core.CreateCancelRequested) {
	run, ok := a.creations.running[createKey(ev.SpaceID, ev.Branch)]
	if !ok {
		return
	}
	run.cancelled, run.reopened = true, ev.Reopened
	if run.cancel != nil {
		run.cancel()
	}
	a.createChanged(run)
}

func (a *App) worktreeMade(space core.ID, branch string) {
	a.worktreeMadeAs(space, branch, "", false)
}

func (a *App) worktreeMadeAs(space core.ID, branch string, made core.ID, madeBranch bool) {
	key := createKey(space, branch)
	pw, ok := a.conc.worktrees[key]
	if !ok || pw.made == nil {
		return
	}
	delete(a.conc.worktrees, key)
	if made != "" {
		pw.made(made, madeBranch)
		return
	}
	if sp, found := a.State.Space(space); found {
		if i := slices.IndexFunc(sp.Worktrees, func(w core.Worktree) bool {
			return w.Branch == branch && a.State.WorktreePlace(w).TaskTerminalWhy() == ""
		}); i >= 0 {
			pw.made(sp.Worktrees[i].ID, false)
			return
		}
	}
	pw.done(errors.New("the worktree is not in the tree once its creation ended"))
}

func (a *App) createFailedFor(space core.ID, branch string, err error) bool {
	key := createKey(space, branch)
	pw, ok := a.conc.worktrees[key]
	if ok {
		delete(a.conc.worktrees, key)
		pw.done(err)
	}
	return ok
}

func (a *App) createFailed(actor analytics.Actor, space core.ID, branch string, err error) {
	if !a.createFailedFor(space, branch, err) {
		a.endedFor(actor, err)
	}
}

type creationCancelled struct{ left string }

func (c creationCancelled) Error() string {
	if c.left != "" {
		return "Cancelled by you · " + c.left
	}
	return "Cancelled by you · nothing was created"
}

func (a *App) createInTerminal(now time.Time, ev core.CreateInTerminalRequested) {
	if run, ok := a.creations.running[createKey(ev.SpaceID, ev.Branch)]; ok {
		if run.noTerminal != "" {
			a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not create worktree " + ev.Branch + " in a terminal", Body: sentenceCase(run.noTerminal) + "."}})
			return
		}
		run.cancelled, run.toTerminal = true, true
		if run.cancel != nil {
			run.cancel()
		}
		return
	}
	a.createInTask(now, ev)
}

func (a *App) createInTask(now time.Time, ev core.CreateInTerminalRequested) {
	sp, ok := a.State.Space(ev.SpaceID)
	if !ok {
		return
	}
	if a.createWaits(now, sp, ev.Branch) {
		return
	}
	sc := worktreeScript(a.Files, sp, core.ScriptOnCreate)
	actor := a.actor
	a.withScript(now, sp, sc, "Creating "+ev.Branch, "", func(now time.Time, run bool) {
		defer a.acting(actor)()
		a.createInTaskWith(now, ev, run, sc.Text)
	})
}

func (a *App) createInTaskWith(now time.Time, ev core.CreateInTerminalRequested, runScript bool, asked string) {
	sp, ok := a.State.Space(ev.SpaceID)
	if !ok {
		return
	}
	settings, err := a.worktreeSettings(sp)
	if err == nil && scriptMoved(settings.OnCreate, asked) {
		a.askAgain(now, sp, "Could not create worktree "+ev.Branch, "on-create", func() { a.createInTask(now, ev) })
		return
	}
	settings.RunScript = runScript && settings.OnCreate == asked
	dir, branch := expandHome(a.Files, sp.Path), ev.Branch
	actor := cmp.Or(a.actor, analytics.Bento)
	if err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not create worktree " + branch, Body: settingsUnread(err), SpacePath: sp.Path}})
		a.createFailed(actor, ev.SpaceID, branch, analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Worktrees.CreateFailed.Other++ }))
		return
	}
	g := a.gitAt(dir)
	a.background(func() {
		existing := worktree.BranchExists(g, branch)
		a.post(func() {
			defer a.acting(actor)()
			a.createInTaskOpen(a.now(), ev, settings, existing)
		})
	})
}

func (a *App) createInTaskOpen(now time.Time, ev core.CreateInTerminalRequested, settings worktree.Settings, existing bool) {
	sp, ok := a.State.Space(ev.SpaceID)
	if !ok {
		return
	}
	dir, branch := expandHome(a.Files, sp.Path), ev.Branch
	actor := cmp.Or(a.actor, analytics.Bento)
	cmd, err := a.Worktrees.CreateCommand(dir, worktree.CreateOptions{Branch: branch, Base: ev.Base, Existing: existing, Settings: settings})
	if err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not create worktree " + branch, Body: errWords(err), SpacePath: sp.Path}})
		a.createFailed(actor, ev.SpaceID, branch, analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Worktrees.CreateFailed.Other++ }))
		return
	}
	if place, perr := worktree.Place(settings.Home, dir, settings.Path, branch); perr == nil {
		tool := a.Worktrees
		a.background(func() { tool.KeepOutOfStatus(dir, place) })
	}
	task := a.openTaskHeld(now, ev.MainID, "Create "+branch, cmd, func(_ time.Time, closeTab func()) {
		a.openCreatedWorktree(ev.SpaceID, branch, func() {
			closeTab()
			a.worktreeMade(ev.SpaceID, branch)
		})
	}, nil)
	a.onTaskFailure(task, func(code int) {
		a.createFailed(actor, ev.SpaceID, branch, analytics.WrapFailure(fmt.Errorf("creating the worktree failed (exit code %d); its tab shows why", code), func(u *reportpb.Usage) { u.Worktrees.CreateFailed.Other++ }))
	})
}

func (a *App) wordsBackLine(space core.ID) string {
	line := " Your words are back in " + a.State.KeyOf(core.KeyNewTab) + " N"
	if sp, ok := a.State.Space(space); ok && sp.Name != "" {
		line += " in " + sp.Name
	}
	return line + "."
}

func (a *App) afterRestart(now time.Time) {
	for _, req := range a.creations.cut {
		gaveBack := slices.ContainsFunc(a.creations.back, func(b core.NewWorktree) bool { return b.SpaceID == req.SpaceID && b.Branch == req.Branch })
		if req.NoTab || req.Moves {
			if gaveBack {
				a.notCreated(now, req)
			}
			continue
		}
		a.lookCut(req, gaveBack)
	}
	a.creations.back, a.creations.cut = nil, nil
	for _, ag := range a.State.Agents {
		for _, it := range ag.Outbox {
			if it.FirstTask && !it.Kept() {
				a.resumeTyping(now, ag, it)
			}
		}
	}
}

func (a *App) notCreated(now time.Time, req core.NewWorktree) {
	a.apply(now, core.AddNotice{Notice: core.Notice{Kind: core.CreateKind, SpaceID: req.SpaceID, Branch: req.Branch,
		Title: req.Branch + " was not created", Body: "bento quit before starting the agent." + a.backLine(req), Retry: req}})
}

type cutLook struct {
	listed, folder string
	err            error
}

func (a *App) lookCut(req core.NewWorktree, gaveBack bool) {
	sp, ok := a.State.Space(req.SpaceID)
	if !ok {
		return
	}
	settings, _ := a.worktreeSettings(sp)
	hook := settings.OnCreate != ""
	if a.State.PlaceIn(req.RemEnv).GoneWhy() != "" {
		if gaveBack {
			a.notCreated(a.now(), req)
		}
		return
	}
	mac := expandHome(a.Files, sp.Path)
	repo, at := a.spaceRepoOn(sp, core.Worktree{RemEnv: req.RemEnv}), ""
	if h, ok := a.State.RemEnv(req.RemEnv); ok {
		if _, wt, err := remEnvWorktreeDirs(h, mac, req.Branch); err == nil {
			at = remenv.RemEnvPath(string(h.ID), remEnvAbs(h, wt))
		}
	} else if p, err := worktree.Place(settings.Home, mac, settings.Path, req.Branch); err == nil {
		at = p
	}
	a.background(func() {
		var look cutLook
		list, err := a.gitAt(repo).List(context.Background())
		if err != nil {
			look.err = err
		}
		for _, w := range list {
			if !w.Main && w.Branch == req.Branch {
				look.listed = w.Path
			}
		}
		if look.listed == "" && at != "" {
			if _, err := a.Files.Lstat(at); err == nil {
				look.folder = at
			}
		}
		a.post(func() { a.sayCut(a.now(), req, gaveBack, hook, look) })
	})
}

func (a *App) sayCut(now time.Time, req core.NewWorktree, gaveBack, hook bool, look cutLook) {
	place := a.State.PlaceName(req.RemEnv)
	back := ""
	if gaveBack {
		back = a.backLine(req)
	}
	n := core.Notice{Kind: core.CreateKind, SpaceID: req.SpaceID, Branch: req.Branch}
	switch {
	case look.listed != "":
		id := a.branchRowIn(req.SpaceID, req.RemEnv, req.Branch)
		if id == "" {
			id = a.adoptWorktree(now, req.SpaceID, req.Branch, listedPath(listPlace{remEnv: req.RemEnv}, look.listed), "")
		}
		n.Title = fmt.Sprintf("bento quit while it made %s on %s", req.Branch, place)
		n.Body = "It is in the tree."
		if hook {
			n.Body += " Its setup script may not have finished."
		}
		n.Body += back
		if id != "" {
			n.Actions = []core.NoticeAction{{Label: "Remove Worktree…", Cmd: core.AskRemoveWorktree{WorktreeID: id, Called: req.Branch + " on " + place}, Plain: true}}
		}
	case look.folder != "":
		n.Title = fmt.Sprintf("bento left a folder at %s on %s", core.PlacePath(look.folder), place)
		n.Body = fmt.Sprintf("bento quit before git finished the worktree %s, so no worktree is listed for it. bento removes no folder by itself.", req.Branch) + back
	case look.err != nil:
		n.Title = fmt.Sprintf("bento quit while it made %s on %s", req.Branch, place)
		n.Body = "bento couldn't read the worktrees there to say whether it is made: " + strings.TrimSuffix(said.Of(look.err), ".") + "." + back
		n.Retry = req
	case gaveBack:
		a.notCreated(now, req)
		return
	default:
		return
	}
	a.apply(now, core.AddNotice{Notice: n})
}

func (a *App) branchRowIn(space, remEnv core.ID, branch string) core.ID {
	sp, ok := a.State.Space(space)
	if !ok {
		return ""
	}
	for i, w := range sp.Worktrees {
		if i > 0 && w.Branch == branch && w.RemEnv == remEnv {
			return w.ID
		}
	}
	return ""
}

func (a *App) resumeTyping(now time.Time, ag core.Agent, it core.OutboxItem) {
	var sp core.Space
	wt, ok := a.State.Worktree(it.WorktreeID)
	for _, s := range a.State.Spaces {
		if slices.ContainsFunc(s.Worktrees, func(w core.Worktree) bool { return w.ID == wt.ID }) {
			sp = s
		}
	}
	if !ok || sp.ID == "" {
		return
	}
	run := &createRun{space: sp.ID, spaceName: sp.Name, branch: wt.Branch, prompt: it.Text, made: wt.ID, agent: ag.ID,
		agentName: agentName(ag), started: it.Created, background: true}
	run.steps = []core.ProgressStep{run.newStep(core.CreateStepTask)}
	run.begin(core.CreateStepTask, it.Created)
	run.stage = core.TaskStage{Runs: true}
	a.apply(now, core.AddNotice{Notice: core.Notice{Kind: core.CreateKind, SpaceID: sp.ID, Branch: wt.Branch, Info: true, Progress: &core.NoticeProgress{Running: true, Started: it.Created}}})
	run.notice = a.State.Notices[len(a.State.Notices)-1].ID
	if a.creations.typing == nil {
		a.creations.typing = map[core.ID]*createRun{}
	}
	a.creations.typing[it.ID] = run
	a.createChanged(run)
	a.followStart(now, run)
}
