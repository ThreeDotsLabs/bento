package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type gitToolArgs struct {
	Worktree string   `json:"worktree"`
	Action   string   `json:"action"`
	Paths    []string `json:"paths"`
	Hunks    []struct {
		Path  string `json:"path"`
		Lines string `json:"lines"`
	} `json:"hunks"`
	Commit  string   `json:"commit"`
	Message string   `json:"message"`
	Space   string   `json:"space"`
	Repo    string   `json:"repo"`
	Number  int      `json:"number"`
	Thread  string   `json:"thread"`
	On      int      `json:"on"`
	Title   *string  `json:"title"`
	Body    *string  `json:"body"`
	Base    *string  `json:"base"`
	Why     string   `json:"why"`
	Ref     string   `json:"ref"`
	After   []string `json:"after"`
}

type gitToolSeen struct {
	place      gitPlace
	dir        string
	at         core.Place
	target     gitdiff.Target
	userEdited []string
	fresh      core.Freshness
	freshKnown bool
	pr         forge.Detail
	prLoaded   bool
	mergedBy   string
	staged     []string
	remEnv     remEnvPlace
	base       core.Worktree
	baseErr    error
	stackDir   string
	stackPlace core.Place
	landSync   remEnvMainSync
	working    core.WorkingAgent
	isWorking  bool
}

func (a *App) gitTool(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	var args gitToolArgs
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	args.Action = strings.TrimSpace(args.Action)
	var seen gitToolSeen
	var refused error
	if err := a.onLoop(ctx, func() { seen, refused = a.gitToolSnapshot(caller, t, args) }); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	if seen.remEnv.outside() && seen.remEnv.repo.Name != "" {
		if err := a.readOutside(ctx, &seen, args.Number); err != nil {
			return nil, err
		}
	}
	if repo := seen.remEnv.repo; repo.Name != "" && (t.Kind == core.KindUpdatePR || t.Kind == core.KindRunCI) {
		f := a.forgeFor(repo)
		if tok := f.Token(); tok != "" {
			if c, err := f.ClientWithToken(tok); err == nil {
				if err := a.refuseArchived(ctx, c, repo); err != nil {
					return nil, err
				}
			}
		}
	}
	var row core.ApprovalItem
	var noun string
	var err error
	switch t.Kind {
	case core.KindRollback:
		row, err = a.rollbackRow(ctx, seen, args)
		noun = "this rollback"
	case core.KindTrackFiles:
		row, err = a.trackRow(ctx, seen, args)
		noun = "this change of what git tracks"
	case core.KindUpdateWorktree:
		if landWords[args.Action] {
			row, err = a.mergeIntoBaseRow(ctx, seen)
			noun = "this merge"
			var up *upToDate
			if errors.As(err, &up) {
				return map[string]any{"staged": false, "note": up.msg}, nil
			}
			if err == nil && landsWithoutCard(caller, seen) {
				return a.landForAgent(ctx, caller, seen)
			}
			break
		}
		noun = "this update"
		if mainWords[args.Action] {
			if lerr := a.onLoop(ctx, func() { row, err = a.remEnvMainToolRow(seen, args.Action) }); lerr != nil {
				return nil, lerr
			}
			var up *upToDate
			if errors.As(err, &up) {
				return map[string]any{"staged": false, "note": up.msg}, nil
			}
			break
		}
		if updateWords[args.Action] {
			row, err = a.autoUpdateRow(ctx, seen, args)
			var up *upToDate
			if errors.As(err, &up) {
				return map[string]any{"staged": false, "note": up.msg}, nil
			}
			break
		}
		var dirty []string
		if args.Action != core.UpdateFetch {
			dirty, err = a.uncommittedTracked(ctx, seen)
		}
		if err == nil {
			row, err = a.updateRow(seen, args, dirty)
		}
	case core.KindRewriteCommits:
		row, err = a.rewriteRow(ctx, seen, args)
		noun = "this rewrite"
	case core.KindUpdatePR:
		row, err = a.updatePRRow(ctx, seen, args)
		noun = "this"
	case core.KindRunCI:
		row, err = a.runCIRow(ctx, seen, raw)
		noun = "this"
	default:
		err = fmt.Errorf("cannot stage %s", t.Kind)
	}
	if err != nil {
		return nil, err
	}
	row.Kind, row.Replaces, row.After = t.Kind, args.Ref, args.After
	if why := strings.TrimSpace(args.Why); why != "" {
		row.Params[core.GitParamWhy] = why
	}
	rows := []core.ApprovalItem{row}
	seen.place.pin(rows, noun)
	var out any
	gone := ""
	if lerr := a.onLoop(ctx, func() {
		if _, _, ok := a.worktreeOf(seen.place.wt.ID); !ok && !seen.remEnv.outside() {
			err = errors.New("the worktree is gone")
			return
		}
		if t.Kind == core.KindUpdateWorktree && rows[0].Replaces != "" && !a.preparesCard(caller.ID) {
			gone, rows[0].Replaces = rows[0].Replaces, ""
		}
		out, err = a.stageBuilt(a.now(), caller, t, rows)
	}); lerr != nil {
		return nil, lerr
	}
	if words, ok := out.(string); ok && err == nil && gone != "" {
		out = words + "\n" + gone + " was a row of a card that is gone: this is a new row."
	}
	return out, err
}

func landsWithoutCard(caller concierge.Caller, seen gitToolSeen) bool {
	return caller.Agent() && caller.RemEnv != "" && !seen.place.notIts && len(seen.staged) == 0 &&
		landsFromRemEnv(seen.place.wt, seen.base) && gitMovesMain(seen.place.sp.Sandbox)
}

func gitMovesMain(sb core.Sandbox) bool {
	return !sb.On() || sb.Git == core.GitCommit && sb.Worktrees == core.WorktreesWrite
}

func (a *App) landForAgent(ctx context.Context, caller concierge.Caller, seen gitToolSeen) (any, error) {
	wt := seen.place.wt
	ended := make(chan rowResult, 1)
	if err := a.onLoop(ctx, func() {
		a.landQuietly(a.now(), wt.ID, caller.ID, func(r rowResult) { ended <- r })
	}); err != nil {
		return nil, err
	}
	select {
	case r := <-ended:
		if r.Err != nil {
			return nil, r.Err
		}
		return map[string]any{"staged": false, "ran": true, "note": r.Note + " (run at once: " + seen.place.sp.Name + " lets its agents move " + seen.base.Branch + " with git)"}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (a *App) landQuietly(now time.Time, wtID, by core.ID, done func(rowResult)) {
	a.mergeIntoBase(now, wtID, true, true, by, cmp.Or(a.actor, analytics.Bento), func(end updateEnd) {
		_, wt, _ := a.worktreeOf(wtID)
		r := updateResult(wt, end)
		if end.err == nil && end.res.Err == nil && end.res.Incoming > 0 {
			a.tellLandedQuietly(by, wt, end.facts.done(end.res.Incoming))
		}
		done(r)
	})
}

func (a *App) tellLandedQuietly(by core.ID, wt core.Worktree, what string) {
	sp, _, _, ok := a.State.Pane(by)
	if !ok {
		return
	}
	ag, _ := a.State.AgentForPane(by)
	who := cmp.Or(ag.Name, "the agent")
	a.apply(a.now(), core.RecordHistory{Entries: []core.HistoryEntry{{
		Stack: "change:" + by, Kind: core.PingChange, AgentID: ag.ID, Quiet: true,
		Title: who + " · " + wt.DisplayName(), Where: sp.Name + " · " + wt.Branch,
		What: strings.ToLower(what[:1]) + what[1:],
	}}})
}

func (a *App) preparesCard(caller core.ID) bool {
	_, ok := a.State.OpenProposalOf(caller)
	return ok
}

func (a *App) gitToolSnapshot(caller concierge.Caller, t concierge.Tool, args gitToolArgs) (gitToolSeen, error) {
	sc := a.scopeOf(caller.ID)
	var seen gitToolSeen
	if t.Kind == core.KindRunCI {
		return a.ciSnapshot(sc, args)
	}
	if t.Kind == core.KindUpdatePR {
		remEnv, err := a.remEnvPlaceOf(sc, args.Space, args.Repo)
		if err != nil {
			return seen, err
		}
		seen.remEnv = remEnv
		if sp := remEnv.sp; len(sp.Worktrees) > 0 {
			seen.stackDir = expandHome(a.Files, sp.Worktrees[0].Path)
			seen.stackPlace = a.State.PlaceIn(sp.Worktrees[0].RemEnv)
		}
		if args.Number <= 0 {
			return seen, errors.New("number is required: the pull request")
		}
		if remEnv.outside() {
			return seen, nil
		}
		sp := remEnv.sp
		if len(sp.Worktrees) == 0 {
			return seen, errors.New("the space has no worktree")
		}
		place, err := a.prPlace(sc, sp, args.Number)
		if err != nil {
			return seen, err
		}
		place.sp = sp
		if place.wt.ID == "" {
			place.wt = sp.Worktrees[0]
		}
		seen.place = place
		seen.pr, seen.prLoaded = a.PRDetail(sp.Worktrees[0].ID, args.Number)
		seen.mergedBy = a.mergedOnCard(caller.ID, sp.ID, args.Number)
		return seen, nil
	}
	place, err := a.gitPlaceOf(sc, args.Worktree)
	if err != nil {
		return seen, err
	}
	if t.Kind == core.KindRewriteCommits && caller.Agent() && caller.Access != core.AgentsReadAsk && place.notIts {
		return seen, fmt.Errorf("%s is not your worktree: your access rewrites only your own worktree's commits. Ask the user, or to choose Read and ask in %s", place.wt.DisplayName(), core.AgentTabsCanPlace)
	}
	seen.place, seen.dir = place, expandHome(a.Files, place.wt.Path)
	seen.at = a.State.WorktreePlace(place.wt)
	seen.target, seen.userEdited = pushTarget(place.wt, place.wt.Branch), slices.Clone(place.wt.UserEdited)
	if t.Kind == core.KindUpdateWorktree {
		seen.fresh, seen.freshKnown = a.Freshness(place.wt.ID)
		seen.freshKnown = seen.freshKnown && seen.fresh.Known
		seen.staged = a.stagedCommitFiles(caller.ID, place.wt.ID, "")
		if landWords[args.Action] {
			seen.base, seen.baseErr = a.baseCheckoutOf(place.sp, place.wt)
			if seen.baseErr == nil {
				seen.landSync = a.landSyncOf(place.wt, seen.base)
				seen.working, seen.isWorking = a.State.WorkingIn(seen.base.ID, sc.pane)
			}
		} else {
			seen.working, seen.isWorking = a.State.WorkingIn(place.wt.ID, sc.pane)
			seen.place.working = nil
		}
	}
	return seen, nil
}

func gitRow(seen gitToolSeen) core.ApprovalItem {
	return core.ApprovalItem{Params: map[string]string{core.GitParamWorktree: string(seen.place.wt.ID)}}
}

func (a *App) uncommittedTracked(ctx context.Context, seen gitToolSeen) ([]string, error) {
	files, err := a.changedFiles(ctx, seen)
	if err != nil {
		return nil, err
	}
	var out []string
	for p, f := range files {
		if f.Kind != gitdiff.Untracked && !slices.Contains(seen.staged, p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (a *App) changedFiles(ctx context.Context, seen gitToolSeen) (map[string]gitdiff.File, error) {
	ch, err := gitdiff.Status(ctx, a.gitAt(seen.dir))
	if err != nil {
		return nil, gitReadFailed("Could not read "+seen.place.wt.DisplayName()+"'s changes", err)
	}
	out := make(map[string]gitdiff.File, len(ch.Files))
	for _, f := range ch.Files {
		out[f.Path] = f
	}
	return out, nil
}

func namedPaths(files map[string]gitdiff.File, paths []string, wt string) ([]string, error) {
	var out []string
	for _, p := range paths {
		p = strings.TrimPrefix(strings.TrimSpace(p), "./")
		if dir, ok := strings.CutSuffix(p, "/"); ok && dir != "" {
			n := 0
			for _, path := range slices.Sorted(mapsKeys(files)) {
				if strings.HasPrefix(path, dir+"/") && !slices.Contains(out, path) {
					out = append(out, path)
					n++
				}
			}
			if n == 0 {
				return nil, fmt.Errorf("%s has no uncommitted change in %s (get_changes lists them)", p, wt)
			}
			continue
		}
		if _, ok := files[p]; !ok {
			return nil, fmt.Errorf("%s has no uncommitted change in %s (get_changes lists them)", p, wt)
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out, nil
}

func mapsKeys(m map[string]gitdiff.File) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func jsonOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (a *App) rollbackRow(ctx context.Context, seen gitToolSeen, args gitToolArgs) (core.ApprovalItem, error) {
	row := gitRow(seen)
	if len(args.Paths) == 0 && len(args.Hunks) == 0 {
		return row, errors.New("give paths (whole files) or hunks (the changes on lines of a file) to roll back")
	}
	wtName := seen.place.wt.DisplayName()
	files, err := a.changedFiles(ctx, seen)
	if err != nil {
		return row, err
	}
	paths, err := namedPaths(files, args.Paths, wtName)
	if err != nil {
		return row, err
	}
	g := a.gitAt(seen.dir)
	blocks := map[string][]core.ChangeBlock{}
	changes := 0
	for _, h := range args.Hunks {
		p := strings.TrimPrefix(strings.TrimSpace(h.Path), "./")
		if _, ok := files[p]; !ok {
			return row, fmt.Errorf("hunks: %s has no uncommitted change in %s (get_changes lists them)", p, wtName)
		}
		if slices.Contains(paths, p) {
			return row, fmt.Errorf("%s is in paths and in hunks: roll back the whole file, or its changes on those lines", p)
		}
		bs, err := blocksOnLines(ctx, g, p, h.Lines)
		if err != nil {
			return row, err
		}
		for _, b := range bs {
			if !slices.Contains(blocks[p], b) {
				blocks[p] = append(blocks[p], b)
				changes++
			}
		}
	}
	row.Params[core.GitParamPaths], row.Params[core.GitParamBlocks] = jsonOf(paths), jsonOf(blocks)
	var parts []string
	if len(paths) > 0 {
		parts = append(parts, plural(len(paths), "file", "files"))
	}
	if changes > 0 {
		in := plural(changes, "change", "changes")
		if len(blocks) == 1 {
			for p := range blocks {
				in += " in " + p
			}
		}
		parts = append(parts, in)
	}
	row.Title = "Roll back " + strings.Join(parts, " and ") + " in " + wtName
	row.Verb = "Roll Back"
	row.Detail = strings.Join(append(slices.Clone(paths), slices.Sorted(func(yield func(string) bool) {
		for p := range blocks {
			if !yield(p) {
				return
			}
		}
	})...), ", ")
	for _, p := range paths {
		if f := files[p]; f.Kind == gitdiff.Untracked || f.Kind == gitdiff.Added {
			row.Facts = append(row.Facts, core.RowFact{Kind: core.FactHeldBack, Path: p, Text: p + " is new: it goes to the Trash"})
		}
	}
	for _, p := range append(slices.Clone(paths), slices.Collect(func(yield func(string) bool) {
		for p := range blocks {
			if !yield(p) {
				return
			}
		}
	})...) {
		if slices.Contains(seen.userEdited, p) {
			row.Facts = append(row.Facts, core.RowFact{Kind: core.FactNotTheirs, Warn: true, Path: p, Text: p + " has your own edits from bento's editor: they go back too"})
		}
	}
	row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Undo in its balloon puts it back, for 10 s after"})
	return row, nil
}

func blocksOnLines(ctx context.Context, g git.Changes, p, lines string) ([]core.ChangeBlock, error) {
	from, to, err := lineRange(lines)
	if err != nil {
		return nil, fmt.Errorf("hunks: %s: %w", p, err)
	}
	d, err := gitdiff.Diff(ctx, g, p, gitdiff.AgainstHead)
	if err != nil {
		return nil, err
	}
	if d.Binary {
		return nil, fmt.Errorf("hunks: %s is binary: roll back the whole file (paths)", p)
	}
	byHunk := map[string]gitdiff.Hunk{}
	for _, h := range d.Hunks {
		byHunk[h.ID] = h
	}
	var out []core.ChangeBlock
	for _, b := range gitdiff.Blocks(d) {
		h := byHunk[b.HunkID]
		n := h.NewStart
		for i := 0; i < b.From; i++ {
			if h.Lines[i].Kind != gitdiff.Removed {
				n++
			}
		}
		first, last := n, n-1
		for i := b.From; i < b.To; i++ {
			if h.Lines[i].Kind == gitdiff.AddedLine {
				last++
			}
		}
		if last < first {
			first, last = n-1, n
		}
		if first <= to && last >= from {
			out = append(out, core.ChangeBlock{HunkID: b.HunkID, From: b.From, To: b.To})
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("hunks: %s has no change on lines %s", p, lines)
	}
	return out, nil
}

func (a *App) trackRow(ctx context.Context, seen gitToolSeen, args gitToolArgs) (core.ApprovalItem, error) {
	row := gitRow(seen)
	wtName := seen.place.wt.DisplayName()
	switch args.Action {
	case core.TrackAdd, core.TrackKeep, core.TrackIgnore, core.TrackExclude:
	default:
		return row, fmt.Errorf("action is %s, %s, %s or %s, not %q", core.TrackAdd, core.TrackKeep, core.TrackIgnore, core.TrackExclude, args.Action)
	}
	if len(args.Paths) == 0 {
		return row, errors.New("paths is required: the files")
	}
	files, err := a.changedFiles(ctx, seen)
	if err != nil {
		return row, err
	}
	paths, err := namedPaths(files, args.Paths, wtName)
	if err != nil {
		return row, err
	}
	for _, p := range paths {
		f := files[p]
		switch {
		case args.Action == core.TrackKeep && f.Kind != gitdiff.Added:
			return row, fmt.Errorf("%s isn't newly added to git: Keep on Disk takes only new files out of git, as its menu entry does (an edit of a tracked file can't leave the changes and stay)", p)
		case args.Action != core.TrackKeep && f.Kind != gitdiff.Untracked:
			return row, fmt.Errorf("%s is no new file git doesn't track: %s takes only those, as its menu entry does", p, core.TrackWords(args.Action))
		}
	}
	row.Params[core.GitParamAction], row.Params[core.GitParamPaths] = args.Action, jsonOf(paths)
	what := plural(len(paths), "file", "files")
	if len(paths) == 1 {
		what = paths[0]
	}
	row.Verb = core.TrackWords(args.Action)
	switch args.Action {
	case core.TrackAdd:
		row.Title = "Add " + what + " to git in " + wtName
	case core.TrackKeep:
		row.Title = "Keep " + what + " on disk, out of git, in " + wtName
	case core.TrackIgnore:
		row.Title = "Add " + what + " to .gitignore in " + wtName
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: ".gitignore is a file of the repository: a commit takes it to everyone"})
	case core.TrackExclude:
		row.Title = "Ignore " + what + " for you in " + wtName
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Written to .git/info/exclude: only on this Mac, in every worktree of the repository, nothing to commit"})
	}
	row.Detail = strings.Join(paths, ", ")
	return row, nil
}

var updateHows = map[string]core.UpdateHow{
	core.UpdateWordBranch:          core.UpdatePullBranch,
	core.UpdateWordMergeIntoBase:   core.UpdateMergeIntoBase,
	core.UpdateWordFastForwardBase: core.UpdateMergeIntoBase,
}

var landWords = map[string]bool{core.UpdateWordMergeIntoBase: true, core.UpdateWordFastForwardBase: true}

var updateWords = map[string]bool{
	core.UpdateWordUpdate: true, core.UpdateWordPull: true, core.UpdateWordRebase: true, core.UpdateWordMerge: true,
	core.UpdateWordMergeAgent: true, core.UpdateWordRebaseAgent: true,
}

type upToDate struct{ msg string }

func (u *upToDate) Error() string { return u.msg }

func (a *App) updateRow(seen gitToolSeen, args gitToolArgs, dirty []string) (core.ApprovalItem, error) {
	row := gitRow(seen)
	wt, sp := seen.place.wt, seen.place.sp
	if args.Action != core.UpdateFetch && args.Action != core.UpdateWordBranch {
		words := []string{core.UpdateWordUpdate, core.UpdateWordMergeIntoBase, core.UpdateWordBranch, core.UpdateFetch, core.UpdateWordFastForwardBase, core.UpdateWordPull, core.UpdateWordRebase, core.UpdateWordMerge, core.UpdateWordMergeAgent, core.UpdateWordRebaseAgent, core.UpdateWordBringMain, core.UpdateWordUseMacMain}
		return row, fmt.Errorf("action is one of %s, not %q", strings.Join(words, ", "), args.Action)
	}
	row.Params[core.GitParamAction] = args.Action
	if args.Action == core.UpdateFetch {
		ref := "origin/" + a.Worktrees.DefaultBranch(expandHome(a.Files, sp.Path))
		row.Title, row.Verb = "Fetch "+ref+" in "+sp.Name, "Fetch"
		row.Detail = "reads what origin has; nothing of yours changes"
		return row, nil
	}
	if !seen.freshKnown {
		return row, fmt.Errorf("bento is still reading how %s stands against its base: call update_worktree again in a moment", wt.DisplayName())
	}
	if seen.fresh.IsBase {
		return row, fmt.Errorf("%s is the base's own checkout (%s): pull_branch pulls a worktree's own branch; update brings origin's new commits here", wt.DisplayName(), wt.Branch)
	}
	if wt.Branch == "" || wt.Branch == "HEAD" {
		return row, fmt.Errorf("%s has no branch checked out to pull", wt.DisplayName())
	}
	if len(dirty) > 0 {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactOverwrite, Warn: true, Text: "uncommitted changes in " + strings.Join(dirty, ", ") + ": the merge stops if it touches them"})
	}
	branch := pushTarget(wt, wt.Branch).String()
	row.Title, row.Verb = "Pull "+branch+" into "+wt.DisplayName(), "Pull"
	if seen.isWorking {
		row.Facts = append(row.Facts, workingFact(seen.working, wt.DisplayName(), 0))
	}
	row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Undo in its balloon puts the branch back; on conflicts it stays open, with Abort"})
	return row, nil
}

func (a *App) autoUpdateRow(ctx context.Context, seen gitToolSeen, args gitToolArgs) (core.ApprovalItem, error) {
	row := gitRow(seen)
	sp, wt := seen.place.sp, seen.place.wt
	name := wt.DisplayName()
	st := a.freshStanding(ctx, sp.ID, wt, seen.at, seen.dir)
	if st.err != nil {
		return row, gitReadFailed("Could not read how "+name+" stands against its base", st.err)
	}
	f := st.f
	if f.OpenWhy != "" {
		return row, errors.New(f.OpenWhy)
	}
	if len(f.Uncommitted) > 0 && len(seen.staged) > 0 {
		f.Uncommitted = slices.DeleteFunc(f.Uncommitted, func(p string) bool { return slices.Contains(seen.staged, p) })
		if len(f.Uncommitted) == 0 {
			f.Uncommitted = nil
			st.f = f
			f.Check = a.checkUpdate(ctx, seen.dir, st)
		}
	}
	word := a.agentWord(wt.ID)
	r := core.UpdateRowOf(core.UpdateRowIn{Fresh: f, Branch: st.branch, Agent: word, Working: seen.working, Works: seen.isWorking, Now: a.now()})
	switch {
	case f.UpdateDue() == "":
		return row, &upToDate{msg: name + " has every commit of " + r.Ref + ": it is up to date, nothing was staged"}
	case r.Greyed:
		return row, fmt.Errorf("%s has uncommitted changes in %s: git won't put commits on top over them. Have them committed first: a commit step of them above this one, or ask the worktree's agent (send_prompts)", name, strings.Join(r.Files, ", "))
	case r.Act == core.UpdateActAgent:
		return a.fixConflictsRow(row, seen, r, st.branch, word)
	}
	row.Params[core.GitParamAction] = core.UpdateWordUpdate
	row.Title, row.Verb = "Update "+name+" from "+r.Ref, "Update"
	row.Detail = r.Line
	if seen.isWorking {
		row.Facts = append(row.Facts, workingFact(seen.working, name, 0))
	}
	row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Undo in its balloon puts the branch back; on conflicts it stays open, with Abort"})
	return row, nil
}

const ffListed = 5

func workingFact(w core.WorkingAgent, where string, files int) core.RowFact {
	return core.RowFact{Kind: core.FactAgentWorks, Warn: true, Text: w.In(where, files)}
}

func (a *App) mergeIntoBaseRow(ctx context.Context, seen gitToolSeen) (core.ApprovalItem, error) {
	row := gitRow(seen)
	row.Params[core.GitParamAction] = core.UpdateWordMergeIntoBase
	if seen.baseErr != nil {
		return row, seen.baseErr
	}
	base, wt := seen.base, seen.place.wt
	l := a.readLand(ctx, wt, base, seen.staged, seen.landSync)
	main, branch := l.main, l.branch
	where := main + "'s checkout (" + base.Path + ")"
	committing := len(seen.staged) > 0
	switch {
	case l.err != nil:
		return row, l.err
	case l.openBase != "":
		return row, errors.New(l.openBase)
	case l.openBranch != "":
		return row, errors.New(l.openBranch)
	case l.arrive == 0 && !committing:
		return row, &upToDate{msg: main + " has every commit of " + branch + " already: it is merged, nothing was staged"}
	case len(l.ignored) > 0:
		return row, errors.New(ignoredRefusal(l.ignored, l.ignoredOwn, l.ignoredIn, l.ignoredPlace, l.ignoredFrom, l.ignoredBranch))
	case len(l.clash) > 0:
		return row, fmt.Errorf("%s has uncommitted changes to %s, which %s's commits change too: git would refuse, and they are the user's to keep. Leave them: tell the user, who commits them there or puts them aside, then stage this again", where, listSome(l.clash, ffListed), branch)
	case len(l.dirty) > 0:
		return row, fmt.Errorf("%s. Have them committed first: a commit step of them above this one, or ask the worktree's agent (send_prompts)", l.dirtyWords())
	case l.check != nil && l.check.Verdict == core.PullConflicts:
		return row, errors.New(l.conflictsForAgent(l.check.Files, a.agentWord(wt.ID)))
	}
	row.Title, row.Verb = branch+" into "+main, "Merge"
	switch {
	case l.arrive > 0 && committing:
		row.Detail = plural(l.arrive, "commit", "commits") + " and those the commit steps above make arrive on " + main + ", in " + base.Path
	case committing:
		row.Detail = "the commits the steps above make arrive on " + main + ", in " + base.Path
	case l.arrive == 1:
		row.Detail = "1 commit arrives on " + main + ", in " + base.Path
	default:
		row.Detail = plural(l.arrive, "commit", "commits") + " arrive on " + main + ", in " + base.Path
	}
	if l.lacks > 0 {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: landFact(l)})
	}
	if seen.isWorking {
		row.Facts = append(row.Facts, workingFact(seen.working, main, l.touched))
	}
	if len(l.stay) > 0 {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "uncommitted changes in " + where + " stay as they are: " + listSome(l.stay, ffListed) + " (the commits don't touch them)"})
	}
	row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "bento runs it on the Mac; Undo in its balloon puts " + main + " back"})
	return row, nil
}

func landFact(l landRead) string {
	them := "them"
	if l.lacks == 1 {
		them = "it"
	}
	how := "bento puts " + l.branch + " on top of " + them + " first"
	if l.merges {
		how = "bento merges " + them + " into " + l.branch + " first"
	}
	head := l.main + " has " + plural(l.lacks, "commit", "commits") + " not in " + l.branch + ": " + how
	switch {
	case l.check == nil:
		return head + " · the commits the steps above make can't be checked before: a conflict stops it with nothing changed"
	case l.check.Verdict == core.PullClean:
		return head + " · no conflicts · not re-tested"
	}
	return head + " · " + core.UncheckedWords(l.check) + ": a conflict stops it with nothing changed"
}

func listSome(names []string, n int) string {
	if len(names) <= n {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:n], ", ") + fmt.Sprintf(" and %d more", len(names)-n)
}

func (a *App) fixConflictsRow(row core.ApprovalItem, seen gitToolSeen, r core.UpdateRow, branch, word string) (core.ApprovalItem, error) {
	sp, wt := seen.place.sp, seen.place.wt
	name := wt.DisplayName()
	if sp.Sandbox.On() && sp.Sandbox.Git != core.GitCommit {
		return row, fmt.Errorf("%s and %s conflict in %s, and %s's sandbox can't commit: the agent could not finish the %s", branch, r.Ref, strings.Join(r.Files, ", "), sp.Name, map[bool]string{false: "merge", true: "rebase"}[r.Rebase])
	}
	row.Params[core.GitParamAction] = core.UpdateWordMergeAgent
	if r.Rebase {
		row.Params[core.GitParamAction] = core.UpdateWordRebaseAgent
	}
	row.Title, row.Verb = "Fix conflicts in "+branch+" with "+word, "Start"
	row.Detail = a.State.Settings.Freshness.AgentTaskFor(r.Rebase, r.Ref, branch, seen.isWorking)
	row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: branch + " and " + r.Ref + " conflict in " + strings.Join(r.Files, ", ") + ": bento's update would stop on them"})
	if seen.isWorking {
		row.Facts = append(row.Facts, workingFact(seen.working, name, 0))
	}
	row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "bento fetches " + r.Ref + ", then a new " + word + " tab in " + name + " starts with this task; when " + r.Ref + " has nothing new, no tab opens"})
	return row, nil
}

func (a *App) rewriteRow(ctx context.Context, seen gitToolSeen, args gitToolArgs) (core.ApprovalItem, error) {
	row := gitRow(seen)
	wtName := seen.place.wt.DisplayName()
	switch args.Action {
	case core.RewriteAmend, core.RewriteReword, core.RewriteUndo:
	default:
		return row, fmt.Errorf("action is %s, %s or %s, not %q", core.RewriteAmend, core.RewriteReword, core.RewriteUndo, args.Action)
	}
	g := a.gitAt(seen.dir)
	log, err := g.Log(ctx, git.LogQuery{Limit: 100, FirstParent: true})
	if err != nil || len(log) == 0 {
		return row, gitReadFailed("Could not read "+wtName+"'s commits", cmp.Or(err, git.ErrNoCommits))
	}
	head := log[0]
	remote := seen.target.Head(ctx, g)
	pushed := func(oid string) bool { return remote != "" && gitdiff.IsAncestor(ctx, g, oid, remote) }
	commit := head
	if args.Action == core.RewriteReword {
		named := strings.TrimSpace(args.Commit)
		if named == "" {
			return row, errors.New("commit is required: the commit to reword, as git log names it")
		}
		i := slices.IndexFunc(log, func(c git.CommitInfo) bool { return len(named) >= 4 && strings.HasPrefix(string(c.Oid), named) })
		if i < 0 {
			return row, fmt.Errorf("%s is not a commit of %s's branch (among its last %d)", named, wtName, len(log))
		}
		commit = log[i]
		if strings.TrimSpace(args.Message) == "" {
			return row, errors.New("message is required: the commit's new message, a subject line, a blank line, then why")
		}
	} else if c := strings.TrimSpace(args.Commit); c != "" && !strings.HasPrefix(string(head.Oid), c) {
		return row, fmt.Errorf("%s isn't %s's last commit (%s %s): %s takes only the last one", c, wtName, head.Short, head.Subject, args.Action)
	}
	if pushed(string(commit.Oid)) {
		return row, fmt.Errorf("%s %s is on %s already: rewriting it here would not change it there, and only commits not pushed are rewritten. Pushed: %s", commit.Short, commit.Subject, seen.target, strings.Join(pushedCommits(log, pushed, commit.Oid), ", "))
	}
	if len(head.Parents) > 1 && args.Action != core.RewriteReword {
		return row, fmt.Errorf("%s's last commit is a merge: %s takes a plain commit", wtName, args.Action)
	}
	short := commit.Short + " " + commit.Subject
	row.Params[core.GitParamAction], row.Params[core.GitParamCommit], row.Params[core.GitParamHead] = args.Action, string(commit.Oid), string(head.Oid)
	switch args.Action {
	case core.RewriteAmend:
		if len(args.Paths) == 0 {
			return row, errors.New("paths is required: the files whose changes go into the last commit; to change its message alone, reword it")
		}
		files, err := a.changedFiles(ctx, seen)
		if err != nil {
			return row, err
		}
		paths, err := namedPaths(files, args.Paths, wtName)
		if err != nil {
			return row, err
		}
		pins, err := gitdiff.PinFiles(a.Files, ctx, g, seen.dir, paths)
		if err != nil {
			return row, gitReadFailed("Could not read the files", err)
		}
		var pinned []core.PinnedFile
		for _, p := range pins {
			pinned = append(pinned, core.PinnedFile{Path: p.Path, Blob: p.Blob, Mode: p.Mode, Gone: p.Gone})
		}
		row.Params[core.GitParamPaths], row.Params[core.GitParamPins] = jsonOf(paths), jsonOf(pinned)
		row.Params[core.GitParamMessage] = strings.TrimSpace(cmp.Or(args.Message, commit.Message))
		row.Title, row.Verb = "Amend "+short+" with "+plural(len(paths), "file", "files"), "Amend"
		row.Detail = strings.Join(paths, ", ")
		row.Editable = []string{core.GitParamMessage}
	case core.RewriteReword:
		row.Params[core.GitParamMessage] = strings.TrimSpace(args.Message)
		row.Title, row.Verb = "Reword "+short, "Reword"
		row.Detail = "to: " + firstLine(args.Message)
		row.Editable = []string{core.GitParamMessage}
	case core.RewriteUndo:
		row.Title, row.Verb = "Undo the commit "+short, "Undo Commit"
		row.Detail = "its files are uncommitted again; its message goes to the Commit window's draft if that is empty"
	}
	row.Detail += " · in " + wtName
	return row, nil
}

func pushedCommits(log []git.CommitInfo, pushed func(string) bool, upTo git.Oid) []string {
	var out []string
	for _, c := range log {
		if pushed(string(c.Oid)) {
			out = append(out, c.Short+" "+c.Subject)
		}
		if c.Oid == upTo || len(out) == 5 {
			break
		}
	}
	return out
}

var prWords = map[string]core.PRActionKind{
	core.PRWordReady:    core.PRReady,
	core.PRWordDraft:    core.PRToDraft,
	core.PRWordUpdate:   core.PRUpdateBranch,
	core.PRWordResolve:  core.PRResolve,
	core.PRWordUnresolv: core.PRResolve,
	core.PRWordStack:    core.PRStackWith,
	core.PRWordUnstack:  core.PRUnstack,
	core.PRWordRebase:   core.PRRebaseStack,
	core.PRWordClose:    core.PRClose,
	core.PRWordReopen:   core.PRReopen,
	core.PRWordEdit:     core.PREdit,
}

func (a *App) mergedOnCard(caller, space core.ID, n int) string {
	card, ok := a.State.ProposalOf(caller)
	if !ok {
		return ""
	}
	for _, rows := range [][]core.ApprovalItem{card.Items, card.Next} {
		for _, it := range rows {
			if it.Kind == core.KindMergePR && it.Param("space") == string(space) && it.Param("number") == strconv.Itoa(n) {
				return it.CallerRef()
			}
		}
	}
	return ""
}

func (a *App) updatePRRow(ctx context.Context, seen gitToolSeen, args gitToolArgs) (core.ApprovalItem, error) {
	remEnv, n := seen.remEnv, args.Number
	w := remEnv.words
	row := core.ApprovalItem{Params: map[string]string{"number": strconv.Itoa(n)}}
	remEnv.put(row.Params)
	if _, ok := prWords[args.Action]; !ok {
		return row, fmt.Errorf("action is ready, draft, update_branch, resolve, unresolve, stack, unstack, rebase_stack, close, reopen or edit, not %q", args.Action)
	}
	if !seen.prLoaded {
		return row, fmt.Errorf("bento hasn't read %s yet: get_pull_request reads it; then call update_pull_request again", w.Ref(n))
	}
	d := seen.pr
	if args.Action == core.PRWordReopen {
		return a.reopenPRRow(row, d, w, remEnv)
	}
	if remEnv.outside() {
		switch args.Action {
		case core.PRWordStack, core.PRWordUnstack, core.PRWordRebase:
			return row, fmt.Errorf("a stack is changed from a space with %s's clone: add it as a space first", remEnv.repo)
		}
	}
	if d.PR.State != "" && d.PR.State != "OPEN" {
		return row, fmt.Errorf("%s is %s: only an open %s changes", w.Ref(n), strings.ToLower(d.PR.State), w.PR)
	}
	row.Params[core.GitParamAction] = args.Action
	pr := w.Ref(n)
	row.Detail = pr + " " + d.PR.Title + " · " + remEnv.name()
	switch args.Action {
	case core.PRWordReady:
		if !d.PR.Draft {
			return row, fmt.Errorf("%s isn't a draft: it is ready for review already", pr)
		}
		row.Title, row.Verb = "Mark "+pr+" ready for review", "Ready for Review"
	case core.PRWordDraft:
		if d.PR.Draft {
			return row, fmt.Errorf("%s is a draft already", pr)
		}
		row.Title, row.Verb = "Convert "+pr+" to a draft", "Convert to Draft"
	case core.PRWordUpdate:
		if !d.CanUpdateBranch || d.Behind == 0 {
			return row, fmt.Errorf("%s's branch has every commit of %s, or %s doesn't let you update it: nothing to update", pr, d.PR.BaseRef, w.Site)
		}
		row.Title, row.Verb = "Update "+pr+"'s branch with "+d.PR.BaseRef, w.Update
		how := w.Site + " merges " + plural(d.Behind, "commit", "commits") + " of " + d.PR.BaseRef + " into " + d.PR.HeadRef
		if merges, _ := a.forgeFor(remEnv.repo).View().Can(forge.CanUpdateByMerge); !merges {
			how = w.Site + " rebases " + d.PR.HeadRef + " onto " + d.PR.BaseRef + ", " + plural(d.Behind, "commit", "commits") + " ahead"
		}
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: how + ": pull it here after"})
	case core.PRWordResolve, core.PRWordUnresolv:
		i := slices.IndexFunc(d.Threads, func(t forge.Thread) bool { return t.ID == strings.TrimSpace(args.Thread) })
		if i < 0 {
			return row, fmt.Errorf("thread is required: a review thread of %s, by its id from get_pull_request", pr)
		}
		t := d.Threads[i]
		resolve := args.Action == core.PRWordResolve
		if t.Resolved == resolve {
			return row, fmt.Errorf("that thread is %s already", map[bool]string{true: "resolved", false: "unresolved"}[resolve])
		}
		who := ""
		if len(t.Comments) > 0 {
			who = t.Comments[0].Author + " on "
		}
		row.Params[core.GitParamThread] = t.ID
		row.Title, row.Verb = "Resolve the thread "+who+t.Path+" on "+pr, "Resolve"
		if !resolve {
			row.Title, row.Verb = "Unresolve the thread "+who+t.Path+" on "+pr, "Unresolve"
		}
	case core.PRWordStack:
		if args.On <= 0 {
			return row, fmt.Errorf("on is required: the %s %s goes on top of, whose branch is its base (%s)", w.PR, pr, d.PR.BaseRef)
		}
		row.Params[core.GitParamOn] = strconv.Itoa(args.On)
		row.Title, row.Verb = "Stack "+pr+" on "+w.Ref(args.On), "Stack"
	case core.PRWordUnstack:
		if d.Stack == nil {
			return row, fmt.Errorf("%s is not in a stack", pr)
		}
		row.Title, row.Verb = "Unstack "+pr+"'s stack", "Unstack"
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Each open " + w.PR + " keeps its base branch; merged ones stay"})
	case core.PRWordClose:
		if seen.mergedBy != "" {
			return row, fmt.Errorf("%s is merged by %s on your card: closing it there too says two things; take one of them back", pr, seen.mergedBy)
		}
		row.Title, row.Verb = "Close "+pr+" "+d.PR.Title, "Close "+w.PRTitle
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Closed without merging; its branch " + d.PR.HeadRef + " stays, and it can be reopened"})
	case core.PRWordEdit:
		return a.editPRRow(ctx, row, d, args, w, remEnv)
	case core.PRWordRebase:
		if d.Stack == nil || len(d.Stack.Entries) < 2 {
			return row, fmt.Errorf("%s is not in a stack", pr)
		}
		if why := a.stackReplayWhyOnce(ctx, seen.stackDir, seen.stackPlace); why != "" {
			return row, errors.New(why + ": it rebases with git replay. Tell the user, who updates git there")
		}
		row.Title, row.Verb = "Rebase "+pr+"'s stack onto "+d.Stack.Base+" and push it", "Rebase Stack"
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactOverwrite, Warn: true, Text: fmt.Sprintf("Replays the stack's %d %s onto %s and force-pushes them with a lease; worktrees on their branches must be clean", len(d.Stack.Entries), w.PRs, d.Stack.Base)})
	}
	return row, nil
}

func (a *App) reopenPRRow(row core.ApprovalItem, d forge.Detail, w forge.Words, remEnv remEnvPlace) (core.ApprovalItem, error) {
	pr := w.Ref(d.PR.Number)
	switch {
	case d.PR.State == "MERGED":
		return row, fmt.Errorf("%s is merged: a merged %s doesn't reopen", pr, w.PR)
	case d.PR.Open():
		return row, fmt.Errorf("%s is open already", pr)
	case d.HeadGone:
		return row, errors.New(forge.ReopenGoneWhy(d, pr))
	}
	row.Params[core.GitParamAction] = core.PRWordReopen
	row.Detail = pr + " " + d.PR.Title + " · " + remEnv.name()
	row.Title, row.Verb = "Reopen "+pr+" "+d.PR.Title, "Reopen "+w.PRTitle
	return row, nil
}

func (a *App) editPRRow(ctx context.Context, row core.ApprovalItem, d forge.Detail, args gitToolArgs, w forge.Words, remEnv remEnvPlace) (core.ApprovalItem, error) {
	pr := w.Ref(d.PR.Number)
	var changed []string
	if args.Title != nil {
		t := strings.TrimSpace(*args.Title)
		switch {
		case t == "":
			return row, errors.New("title must not be empty: omit it to keep " + strconv.Quote(d.PR.Title))
		case t != d.PR.Title:
			row.Params[core.GitParamTitle] = t
			row.Params["title_was"] = d.PR.Title
			row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Title: " + d.PR.Title + " → " + t})
			row.Editable = append(row.Editable, core.GitParamTitle)
			changed = append(changed, "title")
		}
	}
	if args.Body != nil && strings.TrimSpace(*args.Body) != strings.TrimSpace(d.Body) {
		row.Params[core.GitParamBody] = *args.Body
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Description: " + bodyChange(d.Body, *args.Body)})
		row.Editable = append(row.Editable, core.GitParamBody)
		changed = append(changed, "description")
	}
	if args.Base != nil {
		b := strings.TrimSpace(*args.Base)
		switch {
		case b == "":
			return row, errors.New("base must not be empty: omit it to keep " + d.PR.BaseRef)
		case b == d.PR.HeadRef:
			return row, fmt.Errorf("%s is %s's own branch: a %s can't merge into itself", b, pr, w.PR)
		case b != d.PR.BaseRef:
			fact := "Base: " + d.PR.BaseRef + " → " + b
			cmp, err := a.compareWithBase(ctx, remEnv, b, d)
			if err != nil {
				return row, errors.New(hostSentence(w.Site+" can't compare "+b+" with "+d.PR.HeadRef, err) + " Is " + b + " a branch of the repository?")
			}
			fact += fmt.Sprintf(": %s would be in this %s (now %d)", plural(cmp.Ahead, "commit", "commits"), w.PR, len(d.Commits))
			row.Params[core.GitParamBase] = b
			row.Params["base_was"] = d.PR.BaseRef
			row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Warn: cmp.Ahead > len(d.Commits), Text: fact})
			changed = append(changed, "base")
		}
	}
	if len(changed) == 0 {
		return row, fmt.Errorf("nothing to change: give title, body or base, different from what %s has", pr)
	}
	row.Params[core.GitParamAction] = core.PRWordEdit
	row.Detail = pr + " " + d.PR.Title + " · " + remEnv.name()
	row.Title, row.Verb = "Edit "+pr+": "+core.AndList(changed), "Edit "+w.PRTitle
	if b, ok := row.Params[core.GitParamBase]; ok {
		row.Title = "Edit " + pr + ": " + strings.Join(changed, ", ")
		row.Title = strings.Replace(row.Title, "base", "base "+d.PR.BaseRef+" → "+b, 1)
	}
	return row, nil
}

func bodyChange(was, now string) string {
	lines := func(s string) []string {
		if strings.TrimSpace(s) == "" {
			return nil
		}
		return strings.Split(strings.TrimSpace(s), "\n")
	}
	a, b := lines(was), lines(now)
	if len(a) == 0 {
		return fmt.Sprintf("new, %s", plural(len(b), "line", "lines"))
	}
	if len(b) == 0 {
		return "emptied"
	}
	added, removed := 0, 0
	seen := map[string]int{}
	for _, l := range a {
		seen[l]++
	}
	for _, l := range b {
		if seen[l] > 0 {
			seen[l]--
			continue
		}
		added++
	}
	for _, c := range seen {
		removed += c
	}
	return "+" + core.Thousands(added) + " −" + core.Thousands(removed) + " lines"
}

func (a *App) compareWithBase(ctx context.Context, remEnv remEnvPlace, base string, d forge.Detail) (forge.Comparison, error) {
	repo := remEnv.repo
	if !remEnv.outside() {
		a.pulls.mu.Lock()
		repo = a.pulls.space(remEnv.sp.ID).list.Repo
		a.pulls.mu.Unlock()
	}
	c, err := a.repoAPI(repo)
	if err != nil {
		return forge.Comparison{}, err
	}
	head := cmp.Or(d.PR.HeadOID, d.PR.HeadRef)
	return c.Compare(ctx, repo, base, head)
}

func (a *App) executeGitTool(now time.Time, it core.ApprovalItem, by core.ID, done rowDone) {
	if it.Kind == core.KindUpdatePR {
		a.executeUpdatePR(now, it, done)
		return
	}
	if it.Kind == core.KindRunCI {
		a.executeRunCI(now, it, done)
		return
	}
	id := core.ID(it.Param(core.GitParamWorktree))
	sp, wt, ok := a.worktreeOf(id)
	if !ok {
		done.onErr(errors.New("the worktree is gone"))
		return
	}
	switch it.Kind {
	case core.KindRollback:
		a.executeRollback(wt, it, done)
	case core.KindTrackFiles:
		actions := map[string]core.ChangesActionKind{core.TrackAdd: core.ActionTrack, core.TrackKeep: core.ActionUntrack, core.TrackIgnore: core.ActionIgnore, core.TrackExclude: core.ActionExclude}
		action := actions[it.Param(core.GitParamAction)]
		a.changesActionThen(core.ChangesActionRequested{WorktreeID: wt.ID, Action: action, Paths: core.GitPaths(it)}, func(err error) {
			if err != nil {
				done.onErr(gitRowFailed(changesActionName(action)+" failed", err))
				return
			}
			done(rowResult{Note: core.TrackWords(it.Param(core.GitParamAction)) + ": " + strings.Join(core.GitPaths(it), ", ")})
		})
	case core.KindUpdateWorktree:
		if it.Param(core.GitParamAction) == core.UpdateFetch {
			a.fetchByHandThen(now, sp.ID, func(got fetchOutcome) {
				if got.err != nil {
					done.onErr(stepError{err: analytics.WrapFailure(errors.New(gitSentence("Could not fetch "+got.ref, "", got.err)), mainFetchFailed(got.err)), output: keptOutput(got.err)})
					return
				}
				note := "fetched " + got.ref
				if got.counted {
					note += ": " + plural(got.incoming, "new commit", "new commits")
				}
				done(rowResult{Note: note})
			})
			return
		}
		switch act := it.Param(core.GitParamAction); {
		case mainWords[act]:
			a.remEnvMainRowRun(wt.ID, act, done)
		case act == core.UpdateWordMergeAgent || act == core.UpdateWordRebaseAgent:
			a.mergeWithAgentThen(now, wt.ID, act == core.UpdateWordRebaseAgent, "", "", done)
		case updateWords[act]:
			a.autoUpdateThen(now, wt.ID, func(end updateEnd) { done(updateResult(wt, end)) })
		default:
			a.runUpdateThen(now, wt.ID, updateHows[act], by, func(end updateEnd) { done(updateResult(wt, end)) })
		}
	case core.KindRewriteCommits:
		a.executeRewrite(now, wt, it, done)
	default:
		done.onErr(fmt.Errorf("cannot run %s", it.Kind))
	}
}

func (a *App) executeRollback(wt core.Worktree, it core.ApprovalItem, done rowDone) {
	paths, blocks := core.GitPaths(it), core.GitBlocks(it)
	files := slices.Sorted(func(yield func(string) bool) {
		for p := range blocks {
			if !yield(p) {
				return
			}
		}
	})
	note := func() rowResult {
		var parts []string
		if len(paths) > 0 {
			parts = append(parts, plural(len(paths), "file", "files"))
		}
		n := 0
		for _, bs := range blocks {
			n += len(bs)
		}
		if n > 0 {
			parts = append(parts, plural(n, "change", "changes"))
		}
		return rowResult{Note: "rolled back " + strings.Join(parts, " and ") + " · Undo in its balloon for 10 s"}
	}
	var next func(i int)
	next = func(i int) {
		if i == len(files) {
			done(note())
			return
		}
		a.revertThen(core.RevertRequested{WorktreeID: wt.ID, Path: files[i], Blocks: blocks[files[i]]}, func(err error) {
			if err != nil {
				done.onErr(gitRowFailed("Could not roll back the changes to "+files[i], err))
				return
			}
			next(i + 1)
		})
	}
	if len(paths) == 0 {
		next(0)
		return
	}
	a.changesActionThen(core.ChangesActionRequested{WorktreeID: wt.ID, Action: core.ActionRollback, Paths: paths, DeleteUntracked: true}, func(err error) {
		if err != nil {
			done.onErr(gitRowFailed("Could not roll back "+plural(len(paths), "file", "files"), err))
			return
		}
		next(0)
	})
}

func updateResult(wt core.Worktree, end updateEnd) rowResult {
	r := updateOutcome(wt, end)
	if end.err == nil && end.res.Err != nil {
		r.Err = analytics.WrapFailure(r.Err, worktreeUpdateFailed(end.facts, end.res))
	}
	return r
}

func updateOutcome(wt core.Worktree, end updateEnd) rowResult {
	res := end.res
	switch {
	case end.err != nil:
		if se := (stepError{}); errors.As(end.err, &se) {
			return se.result()
		}
		return rowResult{Err: end.err}
	case end.note != "":
		return rowResult{Note: end.note}
	case res.Err == nil:
		r := rowResult{Note: end.facts.done(res.Incoming)}
		if res.Before != "" && res.After != "" && res.Before != res.After {
			r.Note += " · Undo in its balloon"
			if end.facts.quiet {
				r.Note = end.facts.done(res.Incoming) + " · restore can undo it"
			}
		}
		return r
	case len(res.Conflicts) > 0:
		id := ""
		if w := mergedByIDWords(end.facts, res.Onto); w != "" {
			id = " (" + strings.TrimSuffix(w, ".") + ")"
		}
		return stepError{err: fmt.Errorf("conflicts in %s: %s%s; the %s is open in %s: Abort in its balloon, or resolve them", plural(len(res.Conflicts), "file", "files"), strings.Join(res.Conflicts, ", "), id, end.facts.verb(), wt.DisplayName()),
			noRetry: true, retryWhy: "the " + end.facts.verb() + " is open until its conflicts are resolved or it is aborted", output: res.Output}.result()
	case res.Open != "":
		return stepError{err: fmt.Errorf("a %s is open in %s, not started by this update: finish or abort it first", res.Open, wt.DisplayName()), noRetry: true}.result()
	case res.NoBranch:
		return rowResult{Err: fmt.Errorf("%s has no branch %s", end.facts.fetch.Remote, end.facts.fetch.Branch)}
	case len(res.InTheWay) > 0:
		return stepError{err: errors.New(ignoredInTheWayWords(res.InTheWay, res.InTheWayOwn, wt.DisplayName(), end.facts.place, end.facts.ref, res.Branch, "update again")), noRetry: true,
			retryWhy: sameFilesWhy(len(res.InTheWay))}.result()
	case len(overwrittenFiles(res.Output)) > 0:
		words := gitSentence(end.facts.failed(), res.Output, res.Err)
		if end.facts.how == core.UpdateMergeIntoBase {
			words = end.facts.failed() + ": " + landClashWords(end.facts.branch, end.facts.ref, overwrittenFiles(res.Output))
		}
		return stepError{err: errors.New(words), noRetry: true, retryWhy: "the uncommitted changes are still in the way", output: res.Output}.result()
	}
	return rowResult{Err: errors.New(gitSentence(end.facts.failed(), res.Output, res.Err)), Output: res.Output}
}

func (a *App) executeRewrite(now time.Time, wt core.Worktree, it core.ApprovalItem, done rowDone) {
	dir, head := expandHome(a.Files, wt.Path), it.Param(core.GitParamHead)
	moved := stepError{err: errors.New("the branch moved since the card was made: nothing was rewritten"), noRetry: true,
		retryWhy: "the rewrite is of the commits the card read", stageAgain: "rewrite_commits, read on the branch as it is now"}
	switch it.Param(core.GitParamAction) {
	case core.RewriteUndo:
		actor := a.actor
		a.background(func() {
			now, err := gitdiff.Head(context.Background(), a.gitAt(dir))
			a.post(func() {
				defer a.acting(actor)()
				if err == nil && now != head {
					done.fail(moved, func(u *reportpb.Usage) { u.Shipping.CommitsRewritten.Failed++ })
					return
				}
				a.undoCommitThen(core.UndoCommitRequested{WorktreeID: wt.ID, OID: it.Param(core.GitParamCommit)}, func(err error) {
					if err != nil {
						done.onErr(gitRowFailed("Could not undo the commit", err))
						return
					}
					done(rowResult{Note: "the commit's files are uncommitted again; its message is the draft's if the draft was empty"})
				})
			})
		})
	case core.RewriteReword:
		actor := a.actor
		a.background(func() {
			err := rewordFrom(a.gitAt(dir), head, map[string]string{it.Param(core.GitParamCommit): strings.TrimSpace(it.Param(core.GitParamMessage))})
			sha, _ := gitdiff.Head(context.Background(), a.gitAt(dir))
			a.post(func() {
				defer a.acting(actor)()
				a.refreshChanges(wt.ID)
				a.readFreshness(wt.ID)
				if err != nil {
					done.fail(err, func(u *reportpb.Usage) { u.Shipping.CommitsRewritten.Failed++ })
					return
				}
				a.count(func(u *reportpb.Usage) {
					u.Shipping.Ship.CommitReworded++
					u.Shipping.CommitsRewritten.Ok++
				})
				done(rowResult{Note: "reworded " + short(it.Param(core.GitParamCommit)) + "; the branch is at " + short(sha), Out: map[string]string{"commit": sha}})
			})
		})
	case core.RewriteAmend:
		sel := gitdiff.Selection{}
		for _, p := range core.GitPins(it) {
			sel[p.Path] = gitdiff.FileSelection{Blob: p.Blob, Mode: p.Mode, Gone: p.Gone}
		}
		atHead := func(dir string) error {
			if now, err := gitdiff.Head(context.Background(), a.gitAt(dir)); err == nil && now != head {
				return moved
			}
			return nil
		}
		a.commitWith(now, core.CommitRequested{WorktreeID: wt.ID, Message: strings.TrimSpace(it.Param(core.GitParamMessage)), Amend: true}, sel, func(oid string, err error) {
			if err != nil {
				done.fail(err, func(u *reportpb.Usage) { u.Shipping.CommitsRewritten.Failed++ })
				return
			}
			a.count(func(u *reportpb.Usage) { u.Shipping.CommitsRewritten.Ok++ })
			done(rowResult{Out: map[string]string{"commit": oid}, Note: "amended as " + short(oid)})
		}, atHead)
	default:
		done.onErr(fmt.Errorf("unknown rewrite %q", it.Param(core.GitParamAction)))
	}
}

func (a *App) executeUpdatePR(now time.Time, it core.ApprovalItem, done rowDone) {
	if it.Param("space") == "" && it.Param(core.ParamRepo) != "" {
		a.executeOutsidePR(it, done)
		return
	}
	sp, ok := a.State.Space(core.ID(it.Param("space")))
	if !ok || len(sp.Worktrees) == 0 {
		done.onErr(errors.New("the space is gone"))
		return
	}
	n, _ := strconv.Atoi(it.Param("number"))
	on, _ := strconv.Atoi(it.Param(core.GitParamOn))
	word := it.Param(core.GitParamAction)
	act := core.PRAction{WorktreeID: sp.Worktrees[0].ID, Number: n, Kind: prWords[word], ThreadID: it.Param(core.GitParamThread), Resolved: word == core.PRWordResolve, Parent: on}
	if word == core.PRWordEdit {
		act.Change = editOf(it)
	}
	a.whenPRLoaded(sp, n, func(err error) {
		if err != nil {
			done.onErr(err)
			return
		}
		if d, ok := a.PRDetail(sp.Worktrees[0].ID, n); ok {
			if err := stillAsStaged(it, d); err != nil {
				done.onErr(err)
				return
			}
		}
		a.prActionThen(a.now(), act, func(err error) {
			if err != nil {
				done.onErr(err)
				return
			}
			r := rowResult{}
			if d, ok := a.PRDetail(sp.Worktrees[0].ID, n); ok && d.PR.URL != "" {
				r.Out = map[string]string{"url": d.PR.URL}
			}
			done(r)
		})
	})
}

func (a *App) executeOutsidePR(it core.ApprovalItem, done rowDone) {
	n, _ := strconv.Atoi(it.Param("number"))
	word := it.Param(core.GitParamAction)
	act := core.PRAction{Repo: it.Param(core.ParamRepo), Number: n, Kind: prWords[word], ThreadID: it.Param(core.GitParamThread), Resolved: word == core.PRWordResolve}
	if word == core.PRWordEdit {
		act.Change = editOf(it)
	}
	c, repo, err := a.outsideRepo(act.Repo)
	if err != nil {
		done.onErr(err)
		return
	}
	actor := a.actor
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		d, err := c.PRDetail(ctx, repo, n)
		if err == nil {
			err = stillAsStaged(it, d)
		}
		a.post(func() {
			defer a.acting(actor)()
			if err != nil {
				done.onErr(err)
				return
			}
			a.prActionThen(a.now(), act, func(err error) {
				if err != nil {
					done.onErr(err)
					return
				}
				r := rowResult{}
				if d.PR.URL != "" {
					r.Out = map[string]string{"url": d.PR.URL}
				}
				done(r)
			})
		})
	})
}

func editOf(it core.ApprovalItem) core.PRChange {
	var ch core.PRChange
	for _, f := range []struct {
		key string
		to  **string
	}{{core.GitParamTitle, &ch.Title}, {core.GitParamBody, &ch.Body}, {core.GitParamBase, &ch.Base}} {
		if v, ok := it.Params[f.key]; ok {
			v := v
			*f.to = &v
		}
	}
	return ch
}

func stillAsStaged(it core.ApprovalItem, d forge.Detail) error {
	pw := it.PRWords()
	pr, site := pw.Ref(d.PR.Number), pw.SiteName()
	switch it.Param(core.GitParamAction) {
	case core.PRWordClose, core.PRWordEdit:
		if !d.PR.Open() {
			return fmt.Errorf("%s is %s already on %s", pr, strings.ToLower(d.PR.State), site)
		}
	case core.PRWordReopen:
		if d.PR.Open() {
			return fmt.Errorf("%s is open already on %s", pr, site)
		}
		if why := forge.ReopenGoneWhy(d, pr); why != "" {
			return errors.New(why)
		}
		return nil
	default:
		return nil
	}
	if was, ok := it.Params["title_was"]; ok && was != d.PR.Title {
		return stepError{err: fmt.Errorf("%s's title changed on "+site+" since the card was made (now %q): nothing was edited", pr, d.PR.Title), noRetry: true,
			retryWhy: "the edit would undo that change", stageAgain: "the edit, read from what " + site + " has now"}
	}
	if was, ok := it.Params["base_was"]; ok && was != d.PR.BaseRef {
		return stepError{err: fmt.Errorf("%s's base changed on "+site+" since the card was made (now %s): nothing was edited", pr, d.PR.BaseRef), noRetry: true,
			retryWhy: "the edit would undo that change", stageAgain: "the edit, read from what " + site + " has now"}
	}
	return nil
}

func ignoredRefusal(paths []string, own map[string]string, where, place, ref, branch string) string {
	they, it := "They are", "them"
	if len(paths) == 1 {
		they, it = "It is", "it"
	}
	if have, need, ok := gitdiff.InTheWayAllUnsure(paths, own); ok {
		if place == "" {
			place = "this machine"
		}
		ps := strings.Join(paths, ", ")
		return ps + " in " + where + " " + isAreWord(len(paths)) + " ignored by git and may be in the way: git " + have + " on " + place + " can't tell whether " + ref + "'s commits write " + it + ". " + they + " the user's to keep: tell the user, who moves " + it + " away or updates git there to " + need + ", then stage this again"
	}
	return ignoredInTheWayFact(paths, own, where, place, ref, branch) + ", which git would write over without a word. " + they + " the user's to keep: tell the user, who moves " + it + " away, then stage this again"
}

func isAreWord(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}
