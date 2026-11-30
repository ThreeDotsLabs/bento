package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type creations struct {
	running map[string]*createRun
	typing  map[core.ID]*createRun
}

type createRun struct {
	space                 core.ID
	spaceName             string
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
	agentName             string
	parent                core.ID
	background            bool
	noTab                 bool
	made, agent           core.ID
	fromDefault           bool
	defaultBranch         string
	local                 string
	startAt               string
	settings              worktree.Settings
	notice                core.ID
	started               time.Time
	actor                 analytics.Actor
	fromWorktree, fromTab core.ID
	cancelled             bool
	toTerminal            bool
	cancel                context.CancelFunc
	existing              bool
	place                 string
	real                  string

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
				return "Fetched origin/" + r.defaultBranch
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
	if kind == core.CreateStepHook {
		s.QuietAfter = core.PushHookQuiet
		s.QuietText = "Nothing printed for 30 s. A script that asks a question needs a terminal."
		s.QuietAction = &core.NoticeAction{Label: "Run in Terminal", Cmd: core.CreateInTerminal{SpaceID: r.space, Branch: r.branch, Base: r.base}, Quiet: true}
	}
	return s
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
		if s := &r.steps[j]; s.State == core.StepNow {
			s.State, s.End, s.Name = core.StepDone, at, r.stepName(s.Kind, core.StepDone)
		}
	}
	r.steps[i].State, r.steps[i].Start, r.steps[i].Name = core.StepNow, at, r.stepName(kind, core.StepNow)
}

func (r *createRun) end(at time.Time, failed bool, name string) {
	for i := range r.steps {
		s := &r.steps[i]
		if s.State != core.StepNow {
			continue
		}
		s.End = at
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

func (r *createRun) again() core.NewWorktree {
	return core.NewWorktree{SpaceID: r.space, Branch: r.branch, Base: r.base, PullRequest: r.pr, Remote: r.remote, Repo: r.repo, Head: r.head, HeadRepo: r.headRepo, Tab: r.tab, Prompt: r.prompt, Images: r.images,
		Effort: r.effort, Agent: r.pick, Model: r.model, Parent: r.parent, FromDefault: r.fromDefault, Background: r.background, NoTab: r.noTab}
}

func (a *App) defaultBase(ctx context.Context, dir string) (base, branch, local string) {
	r := a.gitAt(dir)
	branch = worktree.DefaultBranch(r)
	if err := gitdiff.FetchBranch(ctx, r, gitdiff.Origin(branch)); err != nil {
		local = originLocal(ctx, r, branch, err)
	}
	if local == "" {
		return "origin/" + branch, branch, ""
	}
	if worktree.BranchExists(r, branch) {
		return branch, branch, local
	}
	return "", branch, local
}

func originLocal(ctx context.Context, r git.Repo, branch string, err error) string {
	if url, uerr := gitdiff.RemoteURL(ctx, r, "origin"); uerr != nil || url == "" {
		return "no remote"
	}
	switch {
	case errors.Is(err, git.ErrNetwork):
		return "origin unreachable"
	case errors.Is(err, git.ErrAuth):
		return "origin refused the sign-in"
	}
	return "origin/" + branch + " did not fetch"
}

func pullRef(remote string, n int) string {
	return fmt.Sprintf("refs/remotes/%s/pull/%d", remote, n)
}

func (a *App) requestCreate(now time.Time, ev core.WorktreeRequested) {
	sp, ok := a.State.Space(ev.SpaceID)
	if !ok {
		return
	}
	sc := worktreeScript(a.Files, sp, core.ScriptOnCreate)
	actor := a.actor
	a.withScript(now, sp, sc, "Creating "+ev.Branch, "", func(now time.Time, run bool) {
		defer a.acting(actor)()
		a.createWith(now, ev, run, sc.Text)
	})
}

func (a *App) createWith(now time.Time, ev core.WorktreeRequested, runScript bool, asked string) {
	sp, ok := a.State.Space(ev.SpaceID)
	if !ok {
		return
	}
	settings, err := a.worktreeSettings(sp)
	if err == nil && scriptMoved(settings.OnCreate, asked) {
		a.requestCreate(now, ev)
		return
	}
	a.PerfEvent(now, "worktree created", ev.Branch)
	settings.RunScript = runScript && settings.OnCreate == asked
	if err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not create worktree " + ev.Branch, Body: err.Error(), SpacePath: sp.Path}})
		a.createFailed(cmp.Or(a.actor, analytics.Bento), ev.SpaceID, ev.Branch, analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Worktrees.CreateFailed.Other++ }))
		return
	}
	run := &createRun{
		space: sp.ID, spaceName: sp.Name, main: ev.MainID, dir: expandHome(a.Files, sp.Path), branch: ev.Branch, base: ev.Base,
		settings: settings, started: now, pr: ev.PullRequest, remote: ev.Remote, repo: ev.Repo, head: ev.Head, headRepo: ev.HeadRepo, words: a.spaceWords(sp.ID), asIs: ev.Existing,
		tab: ev.Tab, prompt: ev.Prompt, images: ev.Images, effort: ev.Effort, pick: ev.Agent, model: ev.Model, parent: ev.Parent, fromDefault: ev.FromDefault,
		background: ev.Background, noTab: ev.NoTab, actor: cmp.Or(a.actor, analytics.Bento),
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
	a.apply(now, core.AddNotice{Notice: core.Notice{Kind: core.CreateKind, SpaceID: sp.ID, Branch: ev.Branch, Info: true, Progress: &core.NoticeProgress{Running: true, Started: now}}})
	run.notice = a.State.Notices[len(a.State.Notices)-1].ID
	a.createAdd(run)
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
	tool, dir := a.Worktrees, run.dir
	opts := worktree.CreateOptions{Branch: run.branch, Base: run.base, Settings: run.settings}
	pr, remote, fromDefault, noTab, words := run.pr, run.remote, run.fromDefault, run.noTab, run.words
	head, sameRepo := run.head, core.PRSource{Repo: run.repo, HeadRepo: run.headRepo}.SameRepo()
	a.background(func() {
		if fromDefault {
			base, branch, local := a.defaultBase(ctx, dir)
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
				run.defaultBranch, run.local, run.startAt = branch, local, base
				for i := range run.steps {
					if s := &run.steps[i]; s.Kind == core.CreateStepFetch {
						s.Sub = local
					}
				}
				run.begin(core.CreateStepAdd, at)
			})
		}
		if pr > 0 {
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
				res := worktree.CreateResult{Err: fmt.Errorf("fetching %s %s from %s: %s", words.PR, words.Ref(pr), remote, cmp.Or(lastGitLine(err.Error()), text)), Stop: worktree.StopOther, Output: cmp.Or(text, err.Error())}
				a.post(func() {
					cancel()
					run.cancel = nil
					a.createEnded(a.now(), run, res)
				})
				return
			}
			opts.Base = ref
			if head != "" && sameRepo {
				if gitdiff.FetchBranch(ctx, a.gitAt(dir), gitdiff.Target{Remote: remote, Branch: head}) == nil {
					opts.Upstream = worktree.Upstream{Remote: remote, Branch: head}
				}
			}
			a.createTold(run, func(at time.Time) { run.begin(core.CreateStepAdd, at) })
		}
		opts.Existing = worktree.BranchExists(a.gitAt(dir), opts.Branch) || run.asIs && worktree.RemoteWithBranch(a.gitAt(dir), opts.Branch) != ""
		if noTab && opts.Existing {
			why := fmt.Sprintf("there is a branch %s already: a conversation goes on in a new branch made from its agent's", opts.Branch)
			a.post(func() {
				cancel()
				run.cancel = nil
				a.createEnded(a.now(), run, worktree.CreateResult{Err: analytics.NewFailure(why, func(u *reportpb.Usage) { u.Worktrees.CreateFailed.BranchExists++ }), Stop: worktree.StopOther, Output: why})
			})
			return
		}
		place, err := worktree.Place(opts.Settings.Home, dir, opts.Settings.Path, opts.Branch)
		if _, serr := a.Files.Stat(place); err != nil || !os.IsNotExist(serr) {
			place = ""
		}
		res := tool.Create(ctx, dir, opts, worktree.CreateWatch{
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
				a.createTold(run, func(at time.Time) {
					run.hook = name
					run.begin(core.CreateStepHook, at)
				})
			},
		})
		made, real := res.Path, ""
		if made == "" {
			made = place
		}
		if made != "" {
			real, _ = a.Files.EvalSymlinks(made)
		}
		a.post(func() {
			cancel()
			run.cancel, run.existing, run.place, run.real = nil, opts.Existing, place, real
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
	p := &core.NoticeProgress{Running: true, Started: run.started, Opened: n.Progress.Opened, Output: run.output.String(), Steps: slices.Clone(run.steps)}
	for _, s := range run.steps {
		if s.State == core.StepNow {
			p.Line = s.Name
		}
	}
	if !run.cancelled && run.made == "" {
		p.Cancel = core.CancelCreate{SpaceID: run.space, Branch: run.branch}
	}
	run.mu.Unlock()
	if run.made != "" {
		n.Open, n.OpenLabel = core.OpenWorktree{ID: run.made}, "Open"
	}
	n.Progress = p
	a.apply(a.now(), core.UpdateNotice{Notice: n})
}

func (a *App) createEnded(now time.Time, run *createRun, res worktree.CreateResult) {
	delete(a.creations.running, createKey(run.space, run.branch))
	stopped := run.toTerminal || run.cancelled || res.Stop == worktree.StopCancelled
	if wt, ok := a.takenIn(run, res.Path); ok && stopped {
		run.mu.Lock()
		run.end(now, true, "Cancelled")
		run.mu.Unlock()
		a.createDone(now, run, run.left(wt))
		a.createFailedFor(run.space, run.branch, errors.New("the creation was stopped before it finished; the worktree is in the tree"))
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
		a.dropCreation(run, res.Path, nil)
		run.mu.Lock()
		run.end(now, true, "Cancelled")
		run.mu.Unlock()
		body := "Nothing was created."
		if res.Path != "" {
			body = "The worktree " + run.branch + " was removed again."
		}
		if run.giveBack(now, a) {
			body += " Your words are back in ⌘T N."
		}
		a.createDone(now, run, core.Notice{Title: "Creation cancelled", Body: body, Retry: run.again()})
		a.createFailedFor(run.space, run.branch, creationCancelled{removed: res.Path != ""})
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
		n := run.failed(res, wt)
		if wt == "" && run.giveBack(now, a) {
			n.Body += " Your words are back in ⌘T N."
		}
		a.createDone(now, run, n)
		a.createFailed(run.actor, run.space, run.branch, createFailure(fmt.Errorf("creating the worktree failed: %s", lastGitLine(res.Output)), res))
		return
	}
	if byTool(run.actor) {
		a.Analytics.CountBy(run.actor, func(u *reportpb.Usage) { u.Worktrees.CreatedFrom.ToolCall++ })
	}
	a.Analytics.Took(now.Sub(run.started), func(t *reportpb.Timings) *reportpb.Spread { return t.WorktreeCreate })
	if run.noTab {
		run.made, run.background = wt, true
		run.mu.Lock()
		run.end(now, false, "")
		run.mu.Unlock()
		a.createDone(now, run, run.madeNotice(now, ""))
		a.worktreeMade(run.space, run.branch)
		return
	}
	run.mu.Lock()
	run.begin(core.CreateStepAgent, now)
	run.mu.Unlock()
	agents := len(a.State.Agents)
	a.apply(now, core.OpenFirstTab{WorktreeID: wt, Background: true})
	a.worktreeMade(run.space, run.branch)
	run.made = wt
	if wtNow, tabNow := a.inFront(); !run.background && wtNow == run.fromWorktree && tabNow == run.fromTab {
		a.apply(now, core.OpenWorktree{ID: wt})
		run.background = false
	} else {
		run.background = true
	}
	if item, ag, ok := a.taskItem(agents, wt, run.prompt); ok {
		run.agent = ag
		run.mu.Lock()
		run.begin(core.CreateStepTask, now)
		run.mu.Unlock()
		if a.creations.typing == nil {
			a.creations.typing = map[core.ID]*createRun{}
		}
		a.creations.typing[item] = run
		a.createChanged(run)
		return
	}
	run.mu.Lock()
	run.end(now, false, "")
	run.mu.Unlock()
	a.createDone(now, run, run.madeNotice(now, ""))
}

func (r *createRun) madeNotice(now time.Time, body string) core.Notice {
	done := core.Notice{Title: "Created " + r.branch, Body: body, Info: true, Until: now.Add(DoneCreateFor)}
	if r.background {
		done.Open, done.OpenLabel = core.OpenWorktree{ID: r.made}, "Open"
	}
	return done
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
			continue
		}
		delete(a.creations.typing, item)
		typed := delivered.AgentID == run.agent && slices.Contains(delivered.ItemIDs, item)
		run.mu.Lock()
		run.end(now, !typed, "")
		run.mu.Unlock()
		body := ""
		if typed {
			body = agentName(ag) + " has your task and is working on it."
		}
		a.createDone(now, run, run.madeNotice(now, body))
	}
}

func (r *createRun) giveBack(now time.Time, a *App) bool {
	if r.prompt == "" || r.tab == core.PaneShell {
		return false
	}
	text, images := r.prompt, r.images
	if sp, ok := a.State.Space(r.space); ok {
		if draft := strings.TrimSpace(sp.TaskDraft); draft != "" && draft != r.prompt {
			text, images = core.JoinPrompts(text, images, draft, sp.TaskDraftImages)
		}
	}
	a.apply(now, core.SetTaskDraft{SpaceID: r.space, Text: text, Images: images})
	return true
}

func (a *App) inFront() (wt, tab core.ID) {
	t, _ := a.State.ActiveTab()
	return a.State.ActiveWorktreeID, t.ID
}

func (a *App) createDone(now time.Time, run *createRun, done core.Notice) {
	if _, ok := a.notice(run.notice); !ok {
		return
	}
	run.mu.Lock()
	done.ID, done.Kind, done.SpaceID, done.Branch = run.notice, core.CreateKind, run.space, run.branch
	if done.Progress == nil {
		done.Progress = &core.NoticeProgress{}
	}
	done.Progress.Output, done.Progress.Steps = run.output.String(), slices.Clone(run.steps)
	done.Progress.Started, done.Progress.Ended = run.started, now
	run.mu.Unlock()
	a.apply(now, core.UpdateNotice{Notice: done})
}

func (r *createRun) failed(res worktree.CreateResult, wt core.ID) core.Notice {
	r.mu.Lock()
	r.end(time.Now(), true, "")
	if res.Output == "" && res.Err != nil {
		r.output.WriteString(res.Err.Error() + "\n")
	}
	output := r.output.String()
	r.mu.Unlock()
	show := core.NoticeAction{Label: "Open Output in a Tab", Cmd: core.OpenOutputTab{WorktreeID: r.main, Name: "Create " + r.branch, Text: output}, Plain: true}
	n := core.Notice{Title: "Could not create " + r.branch, Body: "Nothing was created.", Progress: &core.NoticeProgress{Opened: true}}
	if wt == "" {
		n.Retry, n.Actions = r.again(), []core.NoticeAction{show}
		return n
	}
	n.Title = "Could not finish creating " + r.branch
	n.Body = fmt.Sprintf("The worktree is there, without %s: %s failed.", r.agentName, r.hook)
	show.Plain, show.Quiet = false, true
	remove := core.NoticeAction{Label: "Remove the Worktree", Cmd: core.AskRemoveWorktree{SpaceID: r.space, Branch: r.branch}, Plain: true}
	if r.noTab {
		n.Actions = []core.NoticeAction{remove, show}
		return n
	}
	n.Actions = []core.NoticeAction{
		{Label: "Start " + r.agentName + " Anyway", Cmd: core.NewTab{WorktreeID: wt, Kind: core.PaneAgent, Agent: r.pick, Prompt: r.prompt, Images: r.images, Effort: r.effort, Model: r.model}},
		remove,
		show,
	}
	return n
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
		if path != "" && at == path || run.real != "" && at == run.real || wt.Branch == run.branch {
			return wt, true
		}
	}
	return core.Worktree{}, false
}

func (r *createRun) left(wt core.Worktree) core.Notice {
	r.mu.Lock()
	what := "git"
	if r.hook != "" && slices.ContainsFunc(r.steps, func(s core.ProgressStep) bool { return s.Kind == core.CreateStepHook && s.State != core.StepTodo }) {
		what = r.hook
	}
	r.mu.Unlock()
	n := core.Notice{
		Title: "Creation cancelled",
		Body:  fmt.Sprintf("The worktree %s is already in the tree, so it was left as it is. %s was stopped before it finished.", wt.DisplayName(), what),
		Actions: []core.NoticeAction{
			{Label: "Remove the Worktree", Cmd: core.AskRemoveWorktree{SpaceID: r.space, Branch: r.branch}, Plain: true},
		},
	}
	if r.toTerminal {
		n.Title = "Creation stopped"
	}
	return n
}

func (a *App) dropCreation(run *createRun, path string, then func()) {
	tool, dir, branch, existing := a.Worktrees, run.dir, run.branch, run.existing
	if path == "" {
		path = run.place
	}
	a.background(func() {
		if path != "" {
			tool.Remove(context.Background(), dir, worktree.RemoveOptions{Branch: branch, Path: path, Force: true, NoHooks: true}, worktree.RemoveWatch{})
			if !existing {
				_ = worktree.DeleteBranch(a.gitAt(dir), branch)
			}
		}
		if then != nil {
			a.post(then)
		}
	})
}

func (a *App) cancelCreate(ev core.CreateCancelRequested) {
	run, ok := a.creations.running[createKey(ev.SpaceID, ev.Branch)]
	if !ok {
		return
	}
	run.cancelled = true
	if run.cancel != nil {
		run.cancel()
	}
	a.createChanged(run)
}

func (a *App) worktreeMade(space core.ID, branch string) {
	key := createKey(space, branch)
	pw, ok := a.conc.worktrees[key]
	if !ok || pw.made == nil {
		return
	}
	delete(a.conc.worktrees, key)
	if sp, found := a.State.Space(space); found {
		if i := slices.IndexFunc(sp.Worktrees, func(w core.Worktree) bool { return w.Branch == branch }); i >= 0 {
			pw.made(sp.Worktrees[i].ID)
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

type creationCancelled struct{ removed bool }

func (c creationCancelled) Error() string {
	if c.removed {
		return "Cancelled by you · the worktree was removed again"
	}
	return "Cancelled by you · nothing was created"
}

func (a *App) createInTerminal(now time.Time, ev core.CreateInTerminalRequested) {
	if run, ok := a.creations.running[createKey(ev.SpaceID, ev.Branch)]; ok {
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
		a.createInTask(now, ev)
		return
	}
	settings.RunScript = runScript && settings.OnCreate == asked
	dir, branch := expandHome(a.Files, sp.Path), ev.Branch
	actor := cmp.Or(a.actor, analytics.Bento)
	if err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not create worktree " + branch, Body: err.Error(), SpacePath: sp.Path}})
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
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not create worktree " + branch, Body: err.Error(), SpacePath: sp.Path}})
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

const OutputKept = 7 * 24 * time.Hour

func DefaultOutputDir(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return osdirs.Log(home, "output")
}

func (a *App) openOutputTab(ev core.OutputTabRequested) {
	dir := a.OutputDir
	if dir == "" {
		dir = filepath.Join(a.Files.TempDir(), "bento-output")
	}
	name := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_':
			return r
		}
		return '-'
	}, ev.Name)
	if name == "" {
		name = "output"
	}
	path := filepath.Join(dir, name+a.now().Format("-20060102-150405")+".log")
	a.background(func() {
		err := a.Files.MkdirAll(dir, 0o755)
		if err == nil {
			err = a.Files.WriteFile(path, []byte(ev.Text), 0o644)
		}
		sweepOutput(a.Files, dir)
		a.post(func() {
			now := a.now()
			if err != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not open the output in a tab", Body: err.Error()}})
				return
			}
			a.apply(now, core.OpenFile{WorktreeID: ev.WorktreeID, Path: path, Scratch: true, Pin: true})
		})
	})
}

func sweepOutput(fsys files.FS, dir string) {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > OutputKept {
			_ = fsys.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
