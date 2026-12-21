package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type ciArgs struct {
	Space    string            `json:"space"`
	Action   string            `json:"action"`
	Number   int               `json:"number"`
	RunID    int64             `json:"run_id"`
	JobID    int64             `json:"job_id"`
	Workflow string            `json:"workflow"`
	Branch   string            `json:"branch"`
	Inputs   map[string]string `json:"inputs"`
}

func (a *App) ciRepo(space core.ID) (forge.API, forge.Repo, forge.RepoInfo, error) {
	a.pulls.mu.Lock()
	list := a.pulls.space(space).list
	a.pulls.mu.Unlock()
	if list.Repo.Owner == "" {
		return nil, forge.Repo{}, forge.RepoInfo{}, errors.New("bento hasn't read the space's repository on its host yet")
	}
	c, err := a.repoAPI(list.Repo)
	return c, list.Repo, list.Info, err
}

func runWords(r forge.Run) string {
	name := r.Name
	if name == "" {
		name = fmt.Sprintf("run %d", r.ID)
	}
	if r.Branch != "" {
		name += " on " + r.Branch
	}
	return name
}

func endedWords(conclusion string) string {
	switch conclusion {
	case "failure":
		return "failed"
	case "success":
		return "succeeded"
	case "cancelled":
		return "was cancelled"
	case "":
		return "ended"
	}
	return "ended: " + strings.ReplaceAll(conclusion, "_", " ")
}

func (a *App) runCIRow(ctx context.Context, seen gitToolSeen, raw json.RawMessage) (core.ApprovalItem, error) {
	var args ciArgs
	if err := decode(raw, &args); err != nil {
		return core.ApprovalItem{}, err
	}
	remEnv := seen.remEnv
	row := core.ApprovalItem{Params: map[string]string{}}
	remEnv.put(row.Params)
	if !remEnv.outside() {
		row.Params[core.GitParamWorktree] = string(seen.place.wt.ID)
	}
	word := strings.TrimSpace(args.Action)
	row.Params[core.GitParamAction] = word
	if args.Number > 0 {
		row.Params["number"] = strconv.Itoa(args.Number)
	}
	var c forge.API
	var repo forge.Repo
	var info forge.RepoInfo
	var err error
	if remEnv.outside() {
		c, repo, err = a.outsideRepo(repoRef(remEnv.repo))
		if err == nil && strings.TrimSpace(args.Branch) == "" {
			var f forge.RepoFacts
			if f, err = c.Repository(ctx, repo); err == nil {
				info.DefaultBranch = f.DefaultBranch
			}
		}
	} else {
		c, repo, info, err = a.ciRepo(remEnv.sp.ID)
	}
	if err != nil {
		return row, err
	}
	w := a.repoWords(repo)
	putWords(row.Params, w)
	setRuns := func(runs []int64) {
		b, _ := json.Marshal(runs)
		row.Params[core.CIParamRuns] = string(b)
	}
	ranOn := func(branch string) { row.Params[core.CIParamRunBranch] = branch }
	heads, prs := []string{}, []string{}
	ranAt := func(r forge.Run) {
		ranOn(r.Branch)
		if r.HeadSHA != "" {
			heads = append(heads, r.HeadSHA)
		}
		for _, n := range r.PRs {
			prs = append(prs, strconv.Itoa(n))
		}
		row.Params[core.CIParamRunHeads], row.Params[core.CIParamRunPRs] = strings.Join(heads, ","), strings.Join(prs, ",")
	}
	readRun := func() (forge.Run, error) {
		if args.RunID == 0 {
			return forge.Run{}, fmt.Errorf("run_id is required for %s: a %s's id, from the github server's actions tools or get_pull_request's checks", word, coreWords(w).CIRun())
		}
		r, err := c.RunOf(ctx, repo, args.RunID)
		if err != nil {
			return r, fmt.Errorf("%s can't read %s %d of %s: %w", w.Site, coreWords(w).CIRun(), args.RunID, repo, err)
		}
		ranAt(r)
		return r, nil
	}
	row.Detail = remEnv.detail(repo)
	switch word {
	case core.CIWordRerunFailed:
		if args.RunID == 0 && args.Number > 0 {
			if !seen.prLoaded {
				return row, fmt.Errorf("bento hasn't read %s yet: get_pull_request reads it; then call run_ci again", w.Ref(args.Number))
			}
			runs, names := forge.FailedRuns(seen.pr.Checks)
			if len(runs) == 0 {
				return row, fmt.Errorf("no CI job of %s failed (another app's check is re-run on its side)", w.Ref(args.Number))
			}
			setRuns(runs)
			ranOn(seen.pr.PR.HeadRef)
			row.Params[core.CIParamRunPRs] = strconv.Itoa(args.Number)
			what := core.AndList(names)
			if what == "" {
				what = plural(len(runs), "run", "runs")
			}
			row.Title, row.Verb = fmt.Sprintf("Re-run the failed jobs of %s on %s", what, w.Ref(args.Number)), "Re-run Failed Jobs"
			row.Params["name"] = what
			row.Detail = fmt.Sprintf("%s %s · %s", w.Ref(args.Number), seen.pr.PR.Title, remEnv.name())
			break
		}
		r, err := readRun()
		if err != nil {
			return row, err
		}
		switch {
		case r.Running():
			return row, fmt.Errorf("%s is still running: cancel it, or wait until it ends", runWords(r))
		case r.Conclusion == "success":
			return row, fmt.Errorf("no job of %s failed: rerun_all re-runs every job", runWords(r))
		}
		setRuns([]int64{r.ID})
		row.Params["name"] = r.Name
		row.Title, row.Verb = "Re-run the failed jobs of "+runWords(r), "Re-run Failed Jobs"
	case core.CIWordRerunAll:
		r, err := readRun()
		if err != nil {
			return row, err
		}
		if r.Running() {
			return row, fmt.Errorf("%s is still running: cancel it, or wait until it ends", runWords(r))
		}
		setRuns([]int64{r.ID})
		row.Params["name"] = r.Name
		row.Title, row.Verb = "Re-run every job of "+runWords(r), "Re-run All Jobs"
	case core.CIWordCancel:
		r, err := readRun()
		if err != nil {
			return row, err
		}
		if !r.Running() {
			return row, fmt.Errorf("%s already %s: nothing to cancel", runWords(r), endedWords(r.Conclusion))
		}
		setRuns([]int64{r.ID})
		row.Params["name"] = r.Name
		row.Title, row.Verb = "Cancel "+runWords(r), "Cancel Run"
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Its jobs stop where they are; what they did so far stays"})
	case core.CIWordRerunJob:
		if args.JobID == 0 {
			return row, errors.New("job_id is required for rerun_job: a job's id, from the github server's actions tools or get_pull_request's checks")
		}
		j, err := c.JobOf(ctx, repo, args.JobID)
		if err != nil {
			return row, fmt.Errorf("%s can't read job %d of %s: %w", w.Site, args.JobID, repo, err)
		}
		if j.Status != "" && j.Status != "completed" {
			return row, fmt.Errorf("the job %s is still running: cancel its run, or wait until it ends", j.Name)
		}
		r, _ := c.RunOf(ctx, repo, j.RunID)
		ranAt(r)
		row.Params[core.CIParamJob] = strconv.FormatInt(j.ID, 10)
		row.Params["name"] = j.Name
		row.Title, row.Verb = "Re-run the job "+j.Name+" of "+runWords(r), "Re-run Job"
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "The jobs that need it run again too"})
	case core.CIWordRunWorkflow:
		return a.runWorkflowRow(ctx, row, c, repo, info, args)
	default:
		return row, fmt.Errorf("action is %s, %s, %s, %s or %s, not %q", core.CIWordRerunFailed, core.CIWordRerunAll, core.CIWordRerunJob, core.CIWordCancel, core.CIWordRunWorkflow, word)
	}
	return row, nil
}

func (a *App) runWorkflowRow(ctx context.Context, row core.ApprovalItem, c forge.API, repo forge.Repo, info forge.RepoInfo, args ciArgs) (core.ApprovalItem, error) {
	name := strings.TrimSpace(args.Workflow)
	site := a.repoWords(repo).Site
	branch := strings.TrimSpace(args.Branch)
	if branch == "" {
		branch = info.DefaultBranch
	}
	if branch == "" {
		return row, errors.New("branch is required: the branch the workflow runs on")
	}
	flows, err := c.DispatchWorkflows(ctx, repo, branch)
	if err != nil {
		return row, fmt.Errorf("%s can't list %s's workflows on %s: %w", site, repo, branch, err)
	}
	if name == "" && len(flows) == 1 && site != "GitHub" {
		name = flows[0].Name
	}
	if name == "" {
		return row, errors.New("workflow is required for run_workflow: its file name (deploy.yml) or its name")
	}
	w, ok := findWorkflow(flows, name)
	if !ok {
		names := make([]string, len(flows))
		for i, f := range flows {
			names[i] = f.File()
		}
		if len(names) == 0 {
			return row, fmt.Errorf("no workflow of %s can be run by hand on %s: none has workflow_dispatch there", repo, branch)
		}
		return row, fmt.Errorf("%s can't be run by hand on %s (it isn't there, or it has no workflow_dispatch there); these can: %s", name, branch, strings.Join(names, ", "))
	}
	if miss := forge.MissingInputs(w, args.Inputs); len(miss) > 0 {
		return row, fmt.Errorf("%s needs %s: give it in inputs", w.Name, core.AndList(miss))
	}
	if extra := forge.UnknownInputs(w, args.Inputs); len(extra) > 0 {
		return row, fmt.Errorf("%s has no input %s; its inputs are %s", w.Name, core.AndList(extra), inputNames(w))
	}
	for _, in := range w.Inputs {
		v, given := args.Inputs[in.Name]
		if !given {
			continue
		}
		switch in.Type {
		case "boolean":
			if v != "true" && v != "false" {
				return row, fmt.Errorf("%s is true or false, not %q", in.Name, v)
			}
		case "choice":
			if !slices.Contains(in.Options, v) {
				return row, fmt.Errorf("%s is one of %s, not %q", in.Name, strings.Join(in.Options, ", "), v)
			}
		case "number":
			if _, err := strconv.ParseFloat(v, 64); err != nil {
				return row, fmt.Errorf("%s is a number, not %q", in.Name, v)
			}
		}
	}
	row.Params[core.CIParamWorkflow] = w.File()
	row.Params[core.CIParamRef] = branch
	row.Params["name"] = w.Name
	if len(args.Inputs) > 0 {
		b, _ := json.Marshal(args.Inputs)
		row.Params[core.CIParamInputs] = string(b)
	}
	row.Title, row.Verb = "Run "+w.Name+" on "+branch, "Run Workflow"
	if site != "GitHub" {
		row.Verb = "Run Pipeline"
	}
	var said []string
	for _, in := range w.Inputs {
		v, given := args.Inputs[in.Name]
		switch {
		case given:
			said = append(said, in.Name+": "+v)
		case in.Default != "":
			said = append(said, in.Name+": "+in.Default+" (its default)")
		}
	}
	if len(said) > 0 {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: strings.Join(said, " · ")})
	}
	return row, nil
}

func findWorkflow(flows []forge.Workflow, name string) (forge.Workflow, bool) {
	for _, f := range flows {
		if strings.EqualFold(f.File(), name) || strings.EqualFold(f.Path, name) || strings.EqualFold(f.Name, name) {
			return f, true
		}
	}
	return forge.Workflow{}, false
}

func inputNames(w forge.Workflow) string {
	if len(w.Inputs) == 0 {
		return "none"
	}
	names := make([]string, len(w.Inputs))
	for i, in := range w.Inputs {
		names[i] = in.Name
	}
	return strings.Join(names, ", ")
}

func (a *App) executeRunCI(now time.Time, it core.ApprovalItem, done rowDone) {
	n, _ := strconv.Atoi(it.Param("number"))
	act := core.CIAction{
		WorktreeID: core.ID(it.Param(core.GitParamWorktree)),
		Repo:       it.Param(core.ParamRepo),
		Kind:       core.CIActionKind(it.Param(core.GitParamAction)),
		Runs:       core.CIRuns(it),
		Workflow:   it.Param(core.CIParamWorkflow),
		Ref:        it.Param(core.CIParamRef),
		Number:     n,
		Name:       it.Param("name"),
	}
	act.Job, _ = strconv.ParseInt(it.Param(core.CIParamJob), 10, 64)
	if in := core.CIInputs(it); len(in) > 0 {
		act.Inputs = in
	}
	a.ciActionThen(now, act, func(note, url string, err error) {
		if err != nil {
			done.onErr(err)
			return
		}
		r := rowResult{Note: note}
		if url != "" {
			r.Out = map[string]string{"url": url}
		}
		done(r)
	})
}

var ciDispatchWait = []time.Duration{300 * time.Millisecond, time.Second, 2 * time.Second, 3 * time.Second}

func (a *App) ciAction(now time.Time, act core.CIAction) { a.ciActionThen(now, act, nil) }

func (a *App) ciActionThen(now time.Time, act core.CIAction, then func(note, url string, err error)) {
	finish := func(note, url string, err error) {
		if then != nil {
			then(note, url, err)
		}
	}
	actor := a.actor
	wrote, failed := ciWrite(act.Kind)
	ended := func(err error, why func(*reportpb.Usage)) error {
		if failed == nil {
			return err
		}
		err = counted(err, hostFailed(failed, why))
		if then == nil {
			a.Analytics.Error(a.actorCtx(), err)
		}
		return err
	}
	sp, wt, ok := a.spaceOfWorktree(act.WorktreeID)
	outside := !ok && act.WorktreeID == "" && act.Repo != ""
	if !ok && !outside {
		finish("", "", fmt.Errorf("worktree %s not found", act.WorktreeID))
		return
	}
	var c forge.API
	var repo forge.Repo
	var err error
	if outside {
		c, repo, err = a.outsideRepo(act.Repo)
	} else {
		c, repo, _, err = a.ciRepo(sp.ID)
	}
	if err != nil {
		a.refuse(act, err.Error())
		if c == nil && repo.Host != "" {
			a.apply(now, core.AddNotice{Notice: a.signInNotice(repo.Host)})
		}
		finish("", "", ended(err, hostWhy(err)))
		return
	}
	busy := a.startBusy(act)
	name := act.Name
	if name == "" && len(act.Runs) == 1 {
		name = fmt.Sprintf("run %d", act.Runs[0])
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		var err error
		done, url := "", ""
		switch act.Kind {
		case core.CIRerunFailed:
			for _, r := range act.Runs {
				if err = c.RerunFailedJobs(ctx, repo, r); err != nil {
					break
				}
			}
			done = "Re-running the failed jobs of " + name
		case core.CIRerunAll:
			err = c.RerunRun(ctx, repo, act.Runs[0])
			done = "Re-running every job of " + name
		case core.CIRerunJob:
			err = c.RerunJob(ctx, repo, act.Job)
			done = "Re-running " + name
		case core.CICancel:
			var r forge.Run
			if r, err = c.RunOf(ctx, repo, act.Runs[0]); err == nil && !r.Running() {
				err = fmt.Errorf("%s already %s", runWords(r), endedWords(r.Conclusion))
			}
			if err == nil {
				err = c.CancelRun(ctx, repo, act.Runs[0])
			}
			done = "Cancelled " + name
		case core.CIRunWorkflow:
			at := time.Now().Add(-5 * time.Second)
			err = c.DispatchWorkflow(ctx, repo, act.Workflow, act.Ref, act.Inputs)
			done = "Started " + name + " on " + act.Ref
			if err == nil {
				url = c.WorkflowURL(repo, act.Workflow)
				for _, wait := range ciDispatchWait {
					time.Sleep(wait)
					if r, ok, rerr := c.DispatchedRun(ctx, repo, act.Workflow, act.Ref, at); rerr == nil && ok {
						url = r.URL
						break
					}
				}
			}
		}
		why := hostWhy(err)
		what := "the action"
		if name != "" {
			what += " on " + name
		}
		err = hostRefused(what, a.whyRefused(ctx, c, repo, err))
		a.post(func() {
			defer a.acting(actor)()
			busy(err != nil)
			now := a.now()
			if err != nil {
				err = ended(err, why)
				a.refuse(act, err.Error())
				n := core.Notice{Retry: act}
				hostFailedNotice(&n, a.siteOf(repo)+" refused the action", err)
				a.apply(now, core.AddNotice{Notice: n})
				finish("", "", err)
			} else {
				if wrote != nil {
					a.count(wrote)
				}
				n := core.Notice{Title: done, Info: true}
				if url != "" {
					n.Open, n.OpenLabel = core.OpenURL{URL: url}, "Details ↗"
				}
				a.apply(now, core.AddNotice{Notice: n})
				finish(strings.ToLower(done[:1])+done[1:], url, nil)
			}
			if act.Number > 0 && !outside {
				a.settle(now, "checks:"+repo.String()+"#"+strconv.Itoa(act.Number), func() { a.refreshPRDetail(wt.ID, act.Number) })
			}
		})
	})
}

func (a *App) ciSnapshot(sc toolScope, args gitToolArgs) (gitToolSeen, error) {
	var seen gitToolSeen
	remEnv, err := a.remEnvPlaceOf(sc, args.Space, args.Repo)
	if err != nil {
		return seen, err
	}
	seen.remEnv = remEnv
	if remEnv.outside() {
		return seen, nil
	}
	sp := remEnv.sp
	if len(sp.Worktrees) == 0 {
		return seen, errors.New("the space has no worktree")
	}
	place := gitPlace{sp: sp, wt: sp.Worktrees[0]}
	if args.Number > 0 {
		if p, err := a.prPlace(sc, sp, args.Number); err == nil && p.wt.ID != "" {
			place.wt = p.wt
		}
		seen.pr, seen.prLoaded = a.PRDetail(sp.Worktrees[0].ID, args.Number)
	}
	seen.place = place
	return seen, nil
}

const dispatchFor = 30 * time.Second

func (a *App) DispatchWorkflows(wt core.ID, ref string) ([]forge.Workflow, string) {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return nil, "the worktree is gone"
	}
	a.pulls.mu.Lock()
	s := a.pulls.space(sp.ID)
	repo := s.list.Repo
	token := a.tokenLocked(repo.Host)
	if s.dispatch == nil {
		s.dispatch = map[string]*dispatchRead{}
	}
	now := a.now()
	if r, ok := s.dispatch[ref]; ok && (r.busy || now.Sub(r.at) < dispatchFor) {
		a.pulls.mu.Unlock()
		if r.busy {
			return nil, "reading"
		}
		return r.flows, r.err
	}
	if token == "" || repo.Owner == "" {
		a.pulls.mu.Unlock()
		return nil, a.notSignedIn(repo.Host)
	}
	s.dispatch[ref] = &dispatchRead{busy: true}
	a.pulls.mu.Unlock()
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		c, err := a.forgeFor(repo).ClientWithToken(token)
		var flows []forge.Workflow
		if err == nil {
			flows, err = c.DispatchWorkflows(ctx, repo, ref)
		}
		a.post(func() {
			a.pulls.mu.Lock()
			defer a.pulls.mu.Unlock()
			r := &dispatchRead{flows: flows, at: a.now()}
			if err != nil {
				r.err = hostSentence(a.siteOf(repo)+" can't list "+repo.String()+"'s workflows", err)
			}
			a.pulls.space(sp.ID).dispatch[ref] = r
		})
	})
	return nil, "reading"
}
