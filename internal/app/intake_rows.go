package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

func (a *App) chooseSpace(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Repo   string `json:"repo"`
		Pick   string `json:"pick"`
		Reason string `json:"reason"`
		Path   string `json:"path"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	l, err := a.linkArg(args.Repo, "", 0)
	if err != nil {
		return nil, err
	}
	pick, ok := core.ParseUsePick(strings.TrimSpace(args.Pick))
	if !ok {
		return nil, errors.New("pick is a candidate's pick from find_repository: space:<id>, folder:<path> or clone")
	}
	if strings.TrimSpace(args.Reason) == "" {
		return nil, errors.New("reason is required: the user reads why you picked it")
	}
	if _, contained, err := a.containedOffLoop(ctx, caller); err != nil {
		return nil, err
	} else if contained {
		return nil, errOwnSpaceOnly
	}
	var seen intakeSeen
	if err := a.onLoop(ctx, func() { seen = a.intakeSnapshot() }); err != nil {
		return nil, err
	}
	found := a.matchRepository(ctx, seen, l.Repo)
	p := map[string]string{core.UseParamRepo: l.Repo.String(), core.UseParamPick: strings.TrimSpace(args.Pick), core.UseParamReason: strings.TrimSpace(args.Reason)}
	p[useParamFirst] = p[core.UseParamPick]
	switch {
	case pick.Clone:
		p[core.UseParamPath] = found.Clone.Path
		if path := strings.TrimSpace(args.Path); path != "" {
			p[core.UseParamPath] = path
		}
		if _, err := a.Files.Stat(expandPath(a.Files, p[core.UseParamPath])); err == nil {
			return nil, fmt.Errorf("%s is taken: pass another path", p[core.UseParamPath])
		}
	case pick.Folder != "":
		var seen newSpaceSeen
		if err := a.onLoop(ctx, func() { seen = a.newSpaceSeen() }); err != nil {
			return nil, err
		}
		dir := filepath.Clean(expandPath(a.Files, pick.Folder))
		f, err := a.readNewSpaceFacts(ctx, pick.Folder, dir, seen)
		if err != nil {
			return nil, err
		}
		if f.Create {
			return nil, folderMissing(pick.Folder)
		}
		if !f.Git {
			return nil, errors.New(core.NoGitWhy(pick.Folder))
		}
		facts, _ := json.Marshal(f)
		p[core.UseParamPath], p[core.UseParamNewSpace] = pick.Folder, string(facts)
	}
	p[core.UseParamFirstPath] = p[core.UseParamPath]
	p[core.UseParamURL] = a.cloneURL(l.Repo, found.ssh)
	var options []core.UseOption
	for _, c := range found.Candidates {
		options = append(options, core.UseOption{Pick: c.Pick, Label: candidateLabel(c), Reason: c.Reason, Path: c.Path, Match: c.Match})
	}
	options = append(options, core.UseOption{Pick: "clone", Label: "Clone " + l.Repo.String() + " to " + found.Clone.Path, Reason: found.Clone.Reason, Path: found.Clone.Path})
	if pick.Folder != "" && !slices.ContainsFunc(options, func(o core.UseOption) bool { return o.Pick == p[core.UseParamPick] }) {
		options = append(options, core.UseOption{Pick: p[core.UseParamPick], Label: pick.Folder, Reason: "a folder you chose", Path: pick.Folder})
	}
	list, _ := json.Marshal(options)
	p[core.UseParamOptions] = string(list)
	var out any
	var refused error
	if err := a.onLoop(ctx, func() {
		row, serr := a.useRow(p)
		if serr != nil {
			refused = serr
			return
		}
		t, _ := concierge.Lookup("choose_space")
		out, refused = a.stageBuilt(a.now(), caller, t, []core.ApprovalItem{row})
	}); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	return out, nil
}

func candidateLabel(c candidateOut) string {
	if c.Kind == "space" {
		return c.Space + " · " + c.Path
	}
	return c.Path
}

func (a *App) useRow(p map[string]string) (core.ApprovalItem, error) {
	row := core.ApprovalItem{Kind: core.KindUseSpace, Ref: core.UseSpaceRef(p[core.UseParamRepo]), Params: p,
		Editable: []string{core.UseParamPick, core.UseParamPath, core.UseParamGuardPick}}
	pick, ok := core.ParseUsePick(p[core.UseParamPick])
	if !ok && p[core.UseParamPick] != "" || !ok && p[core.UseParamOptions] == "" {
		return row, errors.New("pick is space:<id>, folder:<path> or clone")
	}
	if pick.Folder != "" {
		p[core.UseParamPath] = pick.Folder
		if p[useParamNameFor] != pick.Folder {
			p[core.UseParamName] = a.freeSpaceName(filepath.Base(expandPath(a.Files, pick.Folder)), p[core.UseParamRepo])
			p[useParamNameFor] = pick.Folder
		}
	}
	row.Title, row.Detail = a.State.UseWords(row)
	switch {
	case p[core.UseParamPick] == "" && p[core.UseParamOptions] != "":
		row.Problem = core.StartPickWhere
	case pick.Space != "":
		if _, ok := a.State.Space(pick.Space); !ok {
			return row, errors.New("that space is gone")
		}
	case pick.Folder != "":
	default:
		if strings.TrimSpace(p[core.UseParamPath]) == "" {
			return row, errors.New("where does the clone go? Set its folder")
		}
		if p[core.UseParamGuard] != "" && p[core.UseParamGuardPick] == "" {
			row.Problem = core.StartPickGuard
		}
	}
	return row, nil
}

const useParamNameFor = "name_for"

const useParamFirst = core.UseParamFirst

func (a *App) stagedUse(sc toolScope, repo string) (core.ApprovalItem, bool) {
	if !strings.Contains(repo, "/") {
		return core.ApprovalItem{}, false
	}
	card, ok := a.State.ProposalOf(cmp.Or(sc.pane, core.CallerConcierge))
	if !ok || !card.Open() && card.State != core.CardRevising {
		return core.ApprovalItem{}, false
	}
	ref := core.UseSpaceRef(repo)
	for _, rows := range [][]core.ApprovalItem{card.Next, card.Items} {
		for _, it := range rows {
			if it.Kind == core.KindUseSpace && it.Ref == ref {
				return it, true
			}
		}
	}
	return core.ApprovalItem{}, false
}

type remoteSeen struct {
	dir, where string
	clone      forge.Repo
}

func (a *App) addRemote(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	items, err := writeItems(raw)
	if err != nil {
		return nil, err
	}
	seen := make([]remoteSeen, len(items))
	if lerr := a.onLoop(ctx, func() {
		sc := a.scopeOf(caller.ID)
		for i, m := range items {
			seen[i] = a.remoteSnapshot(sc, arg(m, "space"))
		}
	}); lerr != nil {
		return nil, lerr
	}
	if err != nil {
		return nil, err
	}
	for i, m := range items {
		l, perr := a.parseLink(arg(m, "remote"))
		if perr != nil {
			continue
		}
		if why := a.remoteTaken(seen[i], arg(m, "name"), l.Repo); why != "" {
			return nil, fmt.Errorf("item %d: %s", i+1, why)
		}
	}
	var out any
	if lerr := a.onLoop(ctx, func() { out, err = a.writeTool(a.now(), caller, t, raw) }); lerr != nil {
		return nil, lerr
	}
	return out, err
}

func (a *App) remoteSnapshot(sc toolScope, space string) remoteSeen {
	if use, ok := a.stagedUse(sc, space); ok {
		pick, _ := core.ParseUsePick(use.Param(core.UseParamPick))
		switch {
		case pick.Space != "":
			if sp, ok := a.State.Space(pick.Space); ok {
				return remoteSeen{dir: expandPath(a.Files, sp.Path), where: sp.Name}
			}
		case pick.Folder != "":
			return remoteSeen{dir: expandPath(a.Files, pick.Folder), where: pick.Folder}
		case pick.Clone:
			repo, _ := a.linkRepo(use.Param(core.UseParamRepo))
			return remoteSeen{clone: repo}
		}
		return remoteSeen{}
	}
	if sp, err := a.findSpace(sc, space); err == nil {
		return remoteSeen{dir: expandPath(a.Files, sp.Path), where: sp.Name}
	}
	return remoteSeen{}
}

func (a *App) remoteTaken(s remoteSeen, name string, repo forge.Repo) string {
	if s.clone.Name != "" {
		if sameRepo(s.clone, repo) {
			return "origin will point at " + repo.String() + " (the clone above): no remote needed"
		}
		if name == "origin" {
			return "origin will be " + s.clone.String() + " (the clone above): pick another name"
		}
		return ""
	}
	if s.dir == "" {
		return ""
	}
	have := a.remotesOf(s.dir)
	for _, r := range have {
		if sameRepo(r.repo, repo) {
			return r.Name + " already points at " + r.Repo + ": no remote needed"
		}
	}
	for _, r := range have {
		if r.Name == strings.TrimSpace(name) {
			return s.where + " has a remote " + r.Name + " already, for " + r.Repo + ": pick another name"
		}
	}
	if u, err := a.remoteURLOf(s.dir, strings.TrimSpace(name)); err == nil {
		return s.where + " has a remote " + strings.TrimSpace(name) + " already, at " + u + ": pick another name"
	}
	return ""
}

func (a *App) addRemoteRow(sc toolScope, p map[string]string) (core.ApprovalItem, error) {
	row := core.ApprovalItem{Params: p, Editable: []string{"name"}}
	name, remote := strings.TrimSpace(p["name"]), strings.TrimSpace(p["remote"])
	if name == "" || strings.ContainsAny(name, " /:") {
		return row, errors.New("name is a remote's name, as upstream")
	}
	l, err := a.parseLink(remote)
	if err != nil {
		return row, fmt.Errorf("remote: %w", err)
	}
	p["name"], p["remote"] = name, l.Repo.String()
	where := ""
	if use, ok := a.stagedUse(sc, p["space"]); ok {
		row.Needs = []core.RowNeed{{Ref: use.Ref}}
		p[core.ParamSpaceRepo], p["space"] = use.Param(core.UseParamRepo), ""
		where = "the repository above"
	} else {
		sp, err := a.findSpace(sc, p["space"])
		if err != nil {
			return row, err
		}
		p["space"] = string(sp.ID)
		where = sp.Name
	}
	row.Title = "Add remote " + name + " → " + p["remote"]
	row.Detail = "in " + where + " · changes the repository's git config"
	return row, nil
}

func (a *App) executeUse(now time.Time, it core.ApprovalItem, done rowDone) {
	pick, _ := core.ParseUsePick(it.Param(core.UseParamPick))
	switch {
	case pick.Space != "":
		sp, ok := a.State.Space(pick.Space)
		if !ok {
			done.onErr(errors.New("the space is gone"))
			return
		}
		done(rowResult{Out: map[string]string{"space": string(sp.ID)}})
	case pick.Folder != "":
		a.addSpaceAt(it, pick.Folder, it.Param(core.UseParamRepo), func(id core.ID, err error) {
			if err != nil {
				done.onErr(err)
				return
			}
			r := rowResult{Out: map[string]string{"space": string(id)}}
			if a.State.NoAgentFor(it) {
				r.Note = noAgentNote
			}
			done(r)
		})
	default:
		card, _ := a.cardOfItem(it.ID)
		a.cloneInto(now, cloneRequest{repo: it.Param(core.UseParamRepo), url: it.Param(core.UseParamURL), path: it.Param(core.UseParamPath),
			guard: it.Param(core.UseParamGuard), pick: it.Param(core.UseParamGuardPick), unread: it.Param(core.UseParamGuardUnread),
			site: it.PRWords().SiteName(),
			card: card.ID, item: it.ID, lenders: it.Lenders()}, done)
	}
}

var noAgentNote = fmt.Sprintf("No agent started: the card added more than %d spaces", core.SpacesWithAgentsMax)

type cloneRun struct {
	repo, url, path string
	card, item      core.ID
	started         time.Time
	mu              sync.Mutex
	posted          bool
	line            string
	output          strings.Builder
	current         string
	step            core.RowProgress
	lenders         []string
	refused         []string
}

type cloneRequest struct {
	repo, url, path string
	guard, pick     string
	site            string
	unread          string
	card, item      core.ID
	lenders         []string
	by              changeBy
	who             analytics.Actor
}

func (a *App) cloneInto(now time.Time, req cloneRequest, done rowDone) {
	dir := expandPath(a.Files, req.path)
	req.by, req.who = a.changeByNow(), cmp.Or(a.actor, analytics.Bento)
	a.background(func() {
		_, err := a.Files.Stat(dir)
		taken := err == nil
		a.post(func() {
			if !taken {
				a.startClone(a.now(), req, done)
				return
			}
			if req.card != "" && a.Dispatch(a.now(), core.RowRefused{CardID: req.card, ItemID: req.item, Problem: core.FolderTaken(req.path, true)}) == nil {
				return
			}
			done.onErr(analytics.WrapFailure(fmt.Errorf("%s is taken", req.path), func(u *reportpb.Usage) { u.NewSpace.Clone.Failed.FolderExists++ }))
		})
	})
}

func (a *App) startClone(now time.Time, req cloneRequest, done rowDone) {
	repo, url, path := req.repo, req.url, req.path
	dir := expandPath(a.Files, path)
	run := &cloneRun{repo: repo, url: url, path: path, card: req.card, item: req.item, started: now, lenders: req.lenders}
	if a.noLend[req.item] {
		run.lenders = nil
	}
	run.step = core.RowProgress{Doing: "Cloning " + repo, Step: connectingTo(url), Started: now, Note: run.lendNote(),
		Cancel: core.CancelRow{CardID: req.card, ItemID: req.item}}
	a.apply(now, core.SetRowProgress{CardID: req.card, ItemID: req.item, Progress: run.step})
	ctx, cancel := context.WithCancel(context.Background())
	if a.rowStops == nil {
		a.rowStops = map[core.ID]context.CancelFunc{}
	}
	a.rowStops[req.item] = cancel
	lenders := make([]string, 0, len(run.lenders))
	for _, l := range run.lenders {
		lenders = append(lenders, expandPath(a.Files, l))
	}
	seen := a.newSpaceSeen()
	a.background(func() {
		var res gitdiff.CloneResult
		if err := a.Files.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			res.Err = err
		} else {
			w := &linesOf{line: func(line string, rewrite bool) { a.cloneTold(run, line, rewrite) }}
			res = gitdiff.RunClone(a.Files, ctx, gitdiff.CloneRun{URL: url, Dir: dir, Lenders: lenders, Out: w,
				Refused: func(lender, _ string) { a.cloneRefused(run, lender) }})
		}
		command := ""
		var read *spaceconfig.Config
		var facts core.NewSpaceFacts
		var factsErr error
		if res.Err == nil {
			cfg, ferr := filedConfig(a.Files, dir)
			if ferr == nil && !core.BuiltInAgentWord(cfg.Agent.Command) {
				command = strings.TrimSpace(cfg.Agent.Command)
			}
			if ferr == nil {
				read = &cfg
			}
			facts, factsErr = a.readNewSpaceFacts(ctx, path, dir, seen)
		}
		a.post(func() {
			defer a.acting(req.who)()
			now := a.now()
			if a.rowStops[req.item] != nil {
				delete(a.rowStops, req.item)
			}
			cancel()
			run.mu.Lock()
			out, step := strings.TrimSpace(run.shown()), run.step
			run.mu.Unlock()
			if res.Err != nil {
				a.cloneFailed(now, run, req, res, step, out, done)
				return
			}
			delete(a.noLend, req.item)
			a.count(func(u *reportpb.Usage) { u.NewSpace.Clone.Ok++ })
			a.Analytics.Took(now.Sub(run.started), func(t *reportpb.Timings) *reportpb.Spread { return t.Clone })
			restore := a.actAs(req.by)
			id, aerr := a.addClonedSpace(now, path, repo, facts)
			restore()
			if aerr != nil {
				a.cloneEnded(now, run, core.Notice{Title: "Cloned " + repo + ", but it is not a space", Body: sentenceCap(fullStop(failWords(aerr)))})
				done.onErr(aerr)
				return
			}
			body := cloneScriptsAsk
			if factsErr != nil {
				body += "\n" + noSandboxWords(factsErr)
			}
			mine := ""
			if read != nil && command == "" {
				mine = a.newSpaceCommand(*read)
			}
			switch {
			case mine != "":
				if err := a.saveSpaceConfig(core.SpaceConfigSaveRequested{Path: path, Command: mine, CommandOnly: true}); err != nil {
					body += "\n" + commandNotWritten(mine, a.State.PlaceNameOfPath(path), path, err)
				}
				body += "\nIts agents run " + a.State.AgentWordName(mine) + ", the " + core.NewSpaceAgentLabel + "."
			case command == "":
			case command == req.guard && (req.pick == core.GuardIts || req.pick == core.GuardPlain):
				answers := a.onlyCommandWaits(id, command)
				if req.pick == core.GuardIts {
					if answers {
						a.apply(now, core.AllowTeamChanges{SpaceID: id, Keys: []string{"agent.command"}})
						body += "\nIts agents start with its command, as you picked: " + command
					} else {
						body += "\nIts files ask to start agents with: " + command
					}
					break
				}
				if answers {
					a.apply(now, core.KeepMineTeamChanges{SpaceID: id, Keys: []string{"agent.command"}})
				}
				if err := a.saveSpaceConfig(core.SpaceConfigSaveRequested{Path: path, Command: spaceconfig.DefaultCommand, CommandOnly: true}); err != nil {
					body += "\n" + commandNotWritten(spaceconfig.DefaultCommand, a.State.PlaceNameOfPath(path), path, err)
				}
				body += "\nIts agents start plain claude, as you picked."
			case a.fileWaits(id) != nil:
				body += "\nIts files ask to start agents with: " + command
			default:
				a.apply(now, core.HoldAgentCommand{SpaceID: id, Command: command, Why: heldWhy(req)})
				body += "\nIts files ask to start agents with: " + command + "\nIts agent waits in its tab for you to choose."
			}
			if w := a.fileWaits(id); w != nil {
				body = strings.Replace(body, cloneScriptsAsk, oswords.Say(core.FileWaitsWords(w.Rows)), 1)
			}
			a.cloneEnded(now, run, core.Notice{Title: "Cloned " + repo + " to " + path, Body: body, Info: true, Until: now.Add(DoneCreateFor)})
			done(rowResult{Out: map[string]string{"space": string(id)}, Note: clonedNote(a.Files, path, now.Sub(run.started), res)})
		})
	})
}

const cloneScriptsAsk = "Its scripts on your Mac ask the first time they would run, each with its text."

func (a *App) onlyCommandWaits(id core.ID, command string) bool {
	sp, ok := a.State.Space(id)
	if !ok {
		return false
	}
	asking := sp.Team.Asking()
	if len(asking) != 1 || asking[0].Key != "agent.command" {
		return false
	}
	v, ok := spacefile.ValueOf(asking[0].Now)
	s, isText := v.(string)
	return ok && isText && strings.TrimSpace(s) == command
}

func heldWhy(req cloneRequest) string {
	switch {
	case req.guard != "":
		return "its command changed since bento read it on " + cmp.Or(req.site, "GitHub")
	case req.unread != "":
		return core.HeldUnreadWhy(req.unread)
	}
	return "bento hadn't seen its command before cloning"
}

func noSandboxWords(err error) string {
	why := failWords(err)
	if !isGits(err) {
		why = sentenceCap(fullStop(why))
	}
	return "It has no sandbox. " + why
}

func commandNotWritten(command, place, root string, err error) string {
	return command + " could not be written to its space.local.yml. " + strings.TrimSuffix(spaceWriteWords(place, root, err), ".") + "."
}

func (a *App) cloneFailed(now time.Time, run *cloneRun, req cloneRequest, res gitdiff.CloneResult, step core.RowProgress, out string, done rowDone) {
	folder := " · the folder was removed"
	if res.Left {
		folder = " · its folder is left at " + run.path
	}
	if res.Cancelled {
		done(rowResult{Err: errors.New("Cancelled by you" + stoppedWhere(step) + folder), Cancelled: true, Output: out})
		return
	}
	reason, network, count := cloneReason(out, res.Err)
	why := "The clone stopped" + stoppedWhere(step) + ": " + reason + folder
	if len(run.lenders) > len(run.refused) && !network {
		if a.noLend == nil {
			a.noLend = map[core.ID]bool{}
		}
		a.noLend[req.item] = true
	}
	failed := core.Notice{Title: "Couldn't clone " + run.repo, Body: why}
	if req.card != "" {
		failed.Retry = core.RetryCardFrom{CardID: req.card, ItemID: req.item, At: now}
	}
	a.cloneEnded(now, run, failed)
	where := "nothing is left at " + run.path
	if res.Left {
		where = "a half-made folder is left at " + run.path + ": Retry From Here needs it gone, or another path"
	}
	facts := "git cloned " + run.repo + " from " + req.url + " into " + run.path + "; " + where
	if network {
		facts += "; it was the network: a retry may work"
	}
	done(rowResult{Err: analytics.WrapFailure(errors.New(why), count), Output: out, Facts: facts})
}

func (a *App) cloneTold(run *cloneRun, line string, rewrite bool) {
	run.mu.Lock()
	run.told(line, rewrite)
	run.stepOf(line, rewrite)
	post := !run.posted
	run.posted = true
	run.mu.Unlock()
	if post {
		a.post(func() { a.cloneProgress(run) })
	}
}

func (a *App) cloneRefused(run *cloneRun, lender string) {
	run.mu.Lock()
	for _, l := range run.lenders {
		if expandPath(a.Files, l) == lender {
			run.refused = append(run.refused, l)
		}
	}
	run.step.Note = run.lendNote()
	post := !run.posted
	run.posted = true
	run.mu.Unlock()
	if post {
		a.post(func() { a.cloneProgress(run) })
	}
}

func (a *App) cloneProgress(run *cloneRun) {
	run.mu.Lock()
	run.posted = false
	p := run.step
	p.Output = run.shown()
	run.mu.Unlock()
	a.apply(a.now(), core.SetRowProgress{CardID: run.card, ItemID: run.item, Progress: p})
}

func (run *cloneRun) told(line string, rewrite bool) {
	run.line = strings.TrimSpace(line)
	if rewrite {
		run.current = line
		return
	}
	if run.current != "" && phaseOf(run.current) != phaseOf(line) {
		run.output.WriteString(run.current + "\n")
	}
	run.current = ""
	run.output.WriteString(line + "\n")
}

func phaseOf(line string) string {
	rest, remote := strings.CutPrefix(strings.TrimSpace(line), "remote: ")
	phase, _, _ := strings.Cut(rest, ":")
	if remote {
		return "remote: " + phase
	}
	return phase
}

func (run *cloneRun) shown() string {
	if run.current == "" {
		return run.output.String()
	}
	return run.output.String() + run.current + "\n"
}

func (run *cloneRun) stepOf(line string, rewrite bool) {
	p := &run.step
	line = strings.TrimSpace(line)
	if g, ok := gitdiff.ParsePushProgress(line); ok {
		p.Step, p.Percent, p.Done, p.Total, p.Line = g.Phase, g.Percent, g.Done, g.Total, transferOf(line)
		if g.Phase == "Resolving deltas" && g.Percent == 100 && !rewrite {
			p.Step, p.Percent, p.Done, p.Total, p.Line = "Checking out files", 0, 0, 0, ""
			if lent := run.lent(); len(lent) > 0 {
				p.Step = "Copying what " + andList(lent) + " " + hasHave(len(lent))
			}
		}
		return
	}
	if m := gitPhase.FindStringSubmatch(line); m != nil {
		p.Step, p.Percent, p.Done, p.Total, p.Line = m[1], 0, 0, 0, ""
		return
	}
	if _, _, ok := gitdiff.RefusedReference(line); ok {
		return
	}
	p.Line = line
}

var gitPhase = regexp.MustCompile(`^(?:remote: )?([A-Z][a-z]+(?: [a-z]+)+): \d`)

func transferOf(line string) string {
	_, rest, ok := strings.Cut(line, "), ")
	if !ok {
		return ""
	}
	rest = strings.TrimSuffix(strings.TrimSpace(rest), ", done.")
	rest = strings.TrimSuffix(rest, ", done")
	if !strings.Contains(rest, "B") {
		return ""
	}
	return strings.ReplaceAll(rest, " | ", " · ")
}

func (run *cloneRun) lent() []string {
	var out []string
	for _, l := range run.lenders {
		if !slices.Contains(run.refused, l) {
			out = append(out, l)
		}
	}
	return out
}

func (run *cloneRun) lendNote() string {
	lent := run.lent()
	switch {
	case len(run.lenders) == 0:
		return ""
	case len(lent) == 0:
		return "Couldn't use " + possessive(andList(run.refused)) + " objects: downloading everything"
	case len(run.refused) > 0:
		return "Couldn't use " + possessive(andList(run.refused)) + " objects; copying what " + andList(lent) + " " + hasHave(len(lent)) + ", then fetching the rest"
	}
	return "Copying what " + andList(lent) + " " + hasHave(len(lent)) + ", then fetching the rest"
}

func hasHave(n int) string {
	if n == 1 {
		return "has"
	}
	return "have"
}

func possessive(s string) string {
	if strings.HasSuffix(s, "s") {
		return s + "'"
	}
	return s + "'s"
}

func connectingTo(url string) string {
	host := url
	if i := strings.Index(host, "://"); i >= 0 {
		host = host[i+3:]
	} else if at := strings.Index(host, "@"); at >= 0 {
		host = host[at+1:]
	}
	host, _, _ = strings.Cut(host, "/")
	host, _, _ = strings.Cut(host, ":")
	if _, after, ok := strings.Cut(host, "@"); ok {
		host = after
	}
	if host == "" {
		return "Connecting"
	}
	return "Connecting to " + host
}

func stoppedWhere(p core.RowProgress) string {
	switch {
	case p.Step == "Receiving objects" && p.Percent > 0:
		return " at " + strconv.Itoa(p.Percent) + "%"
	case p.Step == "" || strings.HasPrefix(p.Step, "Connecting"):
		return ""
	case p.Percent > 0:
		return " at " + strconv.Itoa(p.Percent) + "% of " + lowerFirstWord(p.Step)
	}
	return " while " + lowerFirstWord(p.Step)
}

func lowerFirstWord(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func cloneReason(out string, err error) (string, bool, func(*reportpb.Usage)) {
	why, network, count := cloneReasonOf(out, err)
	if f, ok := analytics.FailureOf(err); ok {
		why, count = err.Error(), f.Count
	}
	return why, network, count
}

func cloneReasonOf(out string, err error) (string, bool, func(*reportpb.Usage)) {
	why, kind := remoteReason(out + "\n" + err.Error())
	count := func(u *reportpb.Usage) { u.NewSpace.Clone.Failed.Other++ }
	switch kind {
	case remoteHostNotFound:
		count = func(u *reportpb.Usage) { u.NewSpace.Clone.Failed.HostNotFound++ }
	case remoteRepositoryNotFound:
		count = func(u *reportpb.Usage) { u.NewSpace.Clone.Failed.RepositoryNotFound++ }
	case remoteSignInRefused:
		count = func(u *reportpb.Usage) { u.NewSpace.Clone.Failed.SignInRefused++ }
	case remoteDiskFull:
		count = func(u *reportpb.Usage) { u.NewSpace.Clone.Failed.DiskFull++ }
	case remoteOther:
		why = gitSaid(out, err)
	}
	return why, kind.network(), count
}

func clonedNote(fsys files.FS, path string, took time.Duration, res gitdiff.CloneResult) string {
	note := "Cloned to " + path + " · " + core.StepTime(took)
	if borrowed := res.Objects - res.Received; len(res.Lent) > 0 && borrowed > 0 && res.Objects > 0 {
		lent := make([]string, 0, len(res.Lent))
		for _, l := range res.Lent {
			lent = append(lent, tildePath(fsys, l))
		}
		note += " · " + core.Thousands(borrowed) + " of " + core.Thousands(res.Objects) + " objects borrowed from " + andList(lent)
	}
	return note
}

func (a *App) cloneEnded(now time.Time, run *cloneRun, done core.Notice) {
	run.mu.Lock()
	done.Row = run.item
	done.Progress = &core.NoticeProgress{Started: run.started, Ended: now, Output: run.shown()}
	run.mu.Unlock()
	a.apply(now, core.AddNotice{Notice: done})
}

func (a *App) executeAddRemote(now time.Time, it core.ApprovalItem, in map[string]string, done rowDone) {
	id := core.ID(it.Param("space"))
	if id == "" {
		id = core.ID(in["space"])
	}
	sp, ok := a.State.Space(id)
	if !ok {
		done.onErr(errors.New("the space is gone"))
		return
	}
	name := it.Param("name")
	l, err := a.parseLink(it.Param("remote"))
	if err != nil {
		done.onErr(analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Spaces.GitRemote.AddFailed++ }))
		return
	}
	a.addRemoteTo(sp, name, l.Repo, it.Param(core.AddRemoteParamURL), func(err error, facts string) {
		if err != nil {
			done(rowResult{Err: err, Facts: facts})
			return
		}
		done(rowResult{Out: map[string]string{"remote": name}})
	})
}

func (a *App) addRemoteTo(sp core.Space, name string, repo forge.Repo, staged string, done func(err error, facts string)) {
	dir := expandPath(a.Files, sp.Path)
	actor := cmp.Or(a.actor, analytics.Bento)
	a.background(func() {
		origin, _ := a.remoteURLOf(dir, "origin")
		a.sshHostOf(origin)
		url := cmp.Or(staged, a.cloneURL(repo, origin))
		var err error
		if have, gerr := a.remoteRepo(dir, name); gerr == nil {
			if !sameRepo(have, repo) {
				err = fmt.Errorf("%s has a remote %s already, for %s", sp.Name, name, have)
			}
		} else {
			err = a.gitAt(dir).CreateRemote(context.Background(), name, url)
			if err == nil {
				a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.Spaces.GitRemote.Added++ })
			}
		}
		facts := ""
		if err != nil {
			err = analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Spaces.GitRemote.AddFailed++ })
			var list []string
			for _, r := range a.remotesOf(dir) {
				list = append(list, r.Name+" → "+r.Repo)
			}
			facts = sp.Name + "'s remotes now: " + cmp.Or(strings.Join(list, ", "), "none")
		}
		a.post(func() { done(err, facts) })
	})
}

type linesOf struct {
	mu        sync.Mutex
	buf       []byte
	line      func(text string, rewrite bool)
	rewriting string
}

func (l *linesOf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf = append(l.buf, p...)
	for {
		i := bytes.IndexAny(l.buf, "\r\n")
		if i < 0 {
			return len(p), nil
		}
		text := strings.TrimSpace(string(l.buf[:i]))
		switch {
		case l.buf[i] == '\r' && text != "":
			l.line(text, true)
			l.rewriting = text
		case l.buf[i] == '\r':
		case text != "":
			l.line(text, false)
			l.rewriting = ""
		case l.rewriting != "":
			l.line(l.rewriting, false)
			l.rewriting = ""
		}
		l.buf = l.buf[i+1:]
	}
}
