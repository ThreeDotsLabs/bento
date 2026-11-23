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
	Number  int      `json:"number"`
	Thread  string   `json:"thread"`
	On      int      `json:"on"`
	Why     string   `json:"why"`
	Ref     string   `json:"ref"`
	After   []string `json:"after"`
}

type gitToolSeen struct {
	place      gitPlace
	dir        string
	target     gitdiff.Target
	userEdited []string
	fresh      core.Freshness
	freshKnown bool
	pr         forge.Detail
	prLoaded   bool
	staged     []string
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
		var dirty []string
		if args.Action != core.UpdateFetch {
			dirty, err = a.uncommittedTracked(ctx, seen)
		}
		if err == nil {
			row, err = a.updateRow(seen, args, dirty)
		}
		noun = "this update"
	case core.KindRewriteCommits:
		row, err = a.rewriteRow(ctx, seen, args)
		noun = "this rewrite"
	case core.KindUpdatePR:
		row, err = a.updatePRRow(seen, args)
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
	if lerr := a.onLoop(ctx, func() {
		if _, _, ok := a.worktreeOf(seen.place.wt.ID); !ok {
			err = errors.New("the worktree is gone")
			return
		}
		out, err = a.stageBuilt(a.now(), caller, t, rows)
	}); lerr != nil {
		return nil, lerr
	}
	return out, err
}

func (a *App) gitToolSnapshot(caller concierge.Caller, t concierge.Tool, args gitToolArgs) (gitToolSeen, error) {
	if err := a.notAnAgentTab(caller); err != nil {
		return gitToolSeen{}, err
	}
	sc := a.scopeOf(caller.ID)
	var seen gitToolSeen
	if t.Kind == core.KindUpdatePR {
		sp, err := a.findSpace(sc, args.Space)
		if err != nil {
			return seen, err
		}
		if args.Number <= 0 {
			return seen, errors.New("number is required: the pull request")
		}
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
	seen.target, seen.userEdited = pushTarget(place.wt, place.wt.Branch), slices.Clone(place.wt.UserEdited)
	if t.Kind == core.KindUpdateWorktree {
		seen.fresh, seen.freshKnown = a.Freshness(place.wt.ID)
		seen.freshKnown = seen.freshKnown && seen.fresh.Known
		seen.staged = a.stagedCommitFiles(caller.ID, place.wt.ID, "")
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
		return nil, fmt.Errorf("reading %s's status: %w", seen.place.wt.DisplayName(), err)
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
	core.UpdateWordPull:   core.UpdatePull,
	core.UpdateWordRebase: core.UpdateRebase,
	core.UpdateWordMerge:  core.UpdateMerge,
	core.UpdateWordBranch: core.UpdatePullBranch,
}

func (a *App) updateRow(seen gitToolSeen, args gitToolArgs, dirty []string) (core.ApprovalItem, error) {
	row := gitRow(seen)
	wt, sp := seen.place.wt, seen.place.sp
	words := []string{core.UpdateFetch, core.UpdateWordPull, core.UpdateWordRebase, core.UpdateWordMerge, core.UpdateWordBranch}
	if !slices.Contains(words, args.Action) {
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
	f := seen.fresh
	ref := cmp.Or(f.Ref, "origin/"+cmp.Or(f.Base, "main"))
	switch args.Action {
	case core.UpdateWordPull:
		if !f.IsBase {
			return row, fmt.Errorf("pull fast-forwards the base's own checkout; %s is on %s, not %s: rebase or merge it, or pull_branch for origin/%s", wt.DisplayName(), wt.Branch, f.Base, wt.Branch)
		}
	case core.UpdateWordRebase, core.UpdateWordMerge, core.UpdateWordBranch:
		if f.IsBase {
			return row, fmt.Errorf("%s is the base's own checkout (%s): pull it, fast-forward only", wt.DisplayName(), wt.Branch)
		}
		if args.Action == core.UpdateWordBranch && (wt.Branch == "" || wt.Branch == "HEAD") {
			return row, fmt.Errorf("%s has no branch checked out to pull", wt.DisplayName())
		}
	}
	if len(dirty) > 0 {
		list := strings.Join(dirty, ", ")
		if args.Action == core.UpdateWordRebase {
			return row, fmt.Errorf("%s has uncommitted changes git won't rebase over: %s. Merge instead (action merge: it goes when the merge touches none of them), or have them committed first: a commit step of them above this one, or ask the worktree's agent (send_prompts)", wt.DisplayName(), list)
		}
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactOverwrite, Warn: true, Text: "uncommitted changes in " + list + ": the merge stops if it touches them"})
	}
	branch := pushTarget(wt, wt.Branch).String()
	switch args.Action {
	case core.UpdateWordPull:
		row.Title, row.Verb = "Pull "+ref+" into "+wt.DisplayName()+" (fast-forward only)", "Pull"
	case core.UpdateWordRebase:
		row.Title, row.Verb = "Rebase "+wt.DisplayName()+" onto "+ref, "Rebase"
	case core.UpdateWordMerge:
		row.Title, row.Verb = "Merge "+ref+" into "+wt.DisplayName(), "Merge"
	case core.UpdateWordBranch:
		row.Title, row.Verb = "Pull "+branch+" into "+wt.DisplayName(), "Pull"
	}
	if args.Action != core.UpdateWordBranch {
		switch f.Behind {
		case 0:
			row.Detail = wt.DisplayName() + " has every commit of " + ref + " as bento last read it"
		default:
			row.Detail = plural(f.Behind, "commit", "commits") + " of " + ref + " arrive"
		}
	}
	if args.Action == core.UpdateWordRebase && f.Pushed && f.PushedAhead > 0 {
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactOverwrite, Warn: true, Text: wt.Branch + " is on " + branch + " already: after the rebase its next push overwrites it, which asks you"})
	}
	row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "Undo in its balloon puts the branch back; on conflicts it stays open, with Abort"})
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
		return row, fmt.Errorf("reading %s's commits: %w", wtName, cmp.Or(err, git.ErrNoCommits))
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
			return row, fmt.Errorf("reading the files: %w", err)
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
		row.Detail = "its files are changes again, its message the draft's"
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
}

func (a *App) updatePRRow(seen gitToolSeen, args gitToolArgs) (core.ApprovalItem, error) {
	sp, n := seen.place.sp, args.Number
	w := a.spaceWords(sp.ID)
	row := core.ApprovalItem{Params: map[string]string{"space": string(sp.ID), "number": strconv.Itoa(n)}}
	putWords(row.Params, w)
	if _, ok := prWords[args.Action]; !ok {
		return row, fmt.Errorf("action is ready, draft, update_branch, resolve, unresolve, stack, unstack or rebase_stack, not %q", args.Action)
	}
	if !seen.prLoaded {
		return row, fmt.Errorf("bento hasn't read %s yet: get_pull_request reads it; then call update_pull_request again", w.Ref(n))
	}
	d := seen.pr
	if d.PR.State != "" && d.PR.State != "OPEN" {
		return row, fmt.Errorf("%s is %s: only an open %s changes", w.Ref(n), strings.ToLower(d.PR.State), w.PR)
	}
	row.Params[core.GitParamAction] = args.Action
	pr := w.Ref(n)
	row.Detail = pr + " " + d.PR.Title + " · " + sp.Name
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
		if merges, _ := a.spaceView(sp.ID).Can(forge.CanUpdateByMerge); !merges {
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
	case core.PRWordRebase:
		if d.Stack == nil || len(d.Stack.Entries) < 2 {
			return row, fmt.Errorf("%s is not in a stack", pr)
		}
		row.Title, row.Verb = "Rebase "+pr+"'s stack onto "+d.Stack.Base+" and push it", "Rebase Stack"
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactOverwrite, Warn: true, Text: fmt.Sprintf("Replays the stack's %d %s onto %s and force-pushes them with a lease; worktrees on their branches must be clean", len(d.Stack.Entries), w.PRs, d.Stack.Base)})
	}
	return row, nil
}

func (a *App) executeGitTool(now time.Time, it core.ApprovalItem, done rowDone) {
	if it.Kind == core.KindUpdatePR {
		a.executeUpdatePR(now, it, done)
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
		a.changesActionThen(core.ChangesActionRequested{WorktreeID: wt.ID, Action: actions[it.Param(core.GitParamAction)], Paths: core.GitPaths(it)}, func(err error) {
			if err != nil {
				done.onErr(err)
				return
			}
			done(rowResult{Note: core.TrackWords(it.Param(core.GitParamAction)) + ": " + strings.Join(core.GitPaths(it), ", ")})
		})
	case core.KindUpdateWorktree:
		if it.Param(core.GitParamAction) == core.UpdateFetch {
			a.fetchByHandThen(now, sp.ID, func(got fetchOutcome) {
				if got.err != nil {
					done.onErr(fmt.Errorf("could not fetch %s: %s", got.ref, lastGitLine(got.err.Error())))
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
		a.runUpdateThen(now, wt.ID, updateHows[it.Param(core.GitParamAction)], func(end updateEnd) { done(updateResult(wt, end)) })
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
				done.onErr(err)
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
			done.onErr(err)
			return
		}
		next(0)
	})
}

func updateResult(wt core.Worktree, end updateEnd) rowResult {
	res := end.res
	switch {
	case end.err != nil:
		return rowResult{Err: end.err}
	case res.Err == nil:
		r := rowResult{Note: end.facts.done(res.Incoming)}
		if res.Before != "" && res.After != "" && res.Before != res.After {
			r.Note += " · Undo in its balloon"
		}
		return r
	case len(res.Conflicts) > 0:
		return stepError{err: fmt.Errorf("conflicts in %s: %s; the %s is open in %s: Abort in its balloon, or resolve them", plural(len(res.Conflicts), "file", "files"), strings.Join(res.Conflicts, ", "), end.facts.verb(), wt.DisplayName()),
			noRetry: true, retryWhy: "the " + end.facts.verb() + " is open until its conflicts are resolved or it is aborted", output: res.Output}.result()
	case res.Open != "":
		return stepError{err: fmt.Errorf("a %s is open in %s, not started by this update: finish or abort it first", res.Open, wt.DisplayName()), noRetry: true}.result()
	case res.NoBranch:
		return rowResult{Err: fmt.Errorf("%s has no branch %s", end.facts.fetch.Remote, end.facts.fetch.Branch)}
	}
	return rowResult{Err: errors.New(end.facts.failed() + ": " + lastGitLine(res.Output)), Output: res.Output}
}

func (a *App) executeRewrite(now time.Time, wt core.Worktree, it core.ApprovalItem, done rowDone) {
	dir, head := expandHome(a.Files, wt.Path), it.Param(core.GitParamHead)
	moved := stepError{err: errors.New("the branch moved since the card was staged: stage it again on the branch as it is now"), noRetry: true,
		retryWhy: "the rewrite is of the commits the card read", stageAgain: "rewrite_commits, read on the branch as it is now"}
	switch it.Param(core.GitParamAction) {
	case core.RewriteUndo:
		a.background(func() {
			now, err := gitdiff.Head(context.Background(), a.gitAt(dir))
			a.post(func() {
				if err == nil && now != head {
					done.onErr(moved)
					return
				}
				a.undoCommitThen(core.UndoCommitRequested{WorktreeID: wt.ID, OID: it.Param(core.GitParamCommit)}, func(err error) {
					if err != nil {
						done.onErr(err)
						return
					}
					done(rowResult{Note: "the commit is back in the changes, its message the draft's"})
				})
			})
		})
	case core.RewriteReword:
		a.background(func() {
			err := rewordFrom(a.gitAt(dir), head, map[string]string{it.Param(core.GitParamCommit): strings.TrimSpace(it.Param(core.GitParamMessage))})
			sha, _ := gitdiff.Head(context.Background(), a.gitAt(dir))
			a.post(func() {
				a.refreshChanges(wt.ID)
				a.readFreshness(wt.ID)
				if err != nil {
					done.onErr(err)
					return
				}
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
				done.onErr(err)
				return
			}
			done(rowResult{Out: map[string]string{"commit": oid}, Note: "amended as " + short(oid)})
		}, atHead)
	default:
		done.onErr(fmt.Errorf("unknown rewrite %q", it.Param(core.GitParamAction)))
	}
}

func (a *App) executeUpdatePR(now time.Time, it core.ApprovalItem, done rowDone) {
	sp, ok := a.State.Space(core.ID(it.Param("space")))
	if !ok || len(sp.Worktrees) == 0 {
		done.onErr(errors.New("the space is gone"))
		return
	}
	n, _ := strconv.Atoi(it.Param("number"))
	on, _ := strconv.Atoi(it.Param(core.GitParamOn))
	word := it.Param(core.GitParamAction)
	act := core.PRAction{WorktreeID: sp.Worktrees[0].ID, Number: n, Kind: prWords[word], ThreadID: it.Param(core.GitParamThread), Resolved: word == core.PRWordResolve, Parent: on}
	a.whenPRLoaded(sp, n, func(err error) {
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
			if d, ok := a.PRDetail(sp.Worktrees[0].ID, n); ok && d.PR.URL != "" {
				r.Out = map[string]string{"url": d.PR.URL}
			}
			done(r)
		})
	})
}
