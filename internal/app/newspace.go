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
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type spaceClone struct {
	notice  core.ID
	started time.Time
	cancel  context.CancelFunc
	mu      sync.Mutex
	line    string
	output  strings.Builder
	posted  bool
	spoke   time.Time
	name    string
	body    string
	silent  bool
}

func (a *App) tickSpaceClones(now time.Time) {
	for _, run := range a.spaceClones {
		if !run.silent && !now.Before(run.spoke.Add(core.SilentAfter)) {
			run.silent = true
			a.cloneSays(now, run, "git has printed nothing for 30 s. Check the network, or press Cancel: "+run.name+" isn't added then.")
		}
	}
}

func (a *App) spaceCloneWake() (next time.Time, ok bool) {
	for _, run := range a.spaceClones {
		if at := run.spoke.Add(core.SilentAfter); !run.silent && (!ok || at.Before(next)) {
			next, ok = at, true
		}
	}
	return next, ok
}

func (a *App) cloneSays(now time.Time, run *spaceClone, body string) {
	if n, ok := a.notice(run.notice); ok && n.Progress != nil && n.Progress.Running {
		n.Body = body
		a.apply(now, core.UpdateNotice{Notice: n})
	}
}

func (a *App) createSpace(now time.Time, c core.CreateSpace) {
	if strings.TrimSpace(c.Clone) == "" {
		a.addCreatedSpace(now, c, "")
		return
	}
	a.cloneNewSpace(now, c)
}

func (a *App) cloneNewSpace(now time.Time, c core.CreateSpace) {
	path := c.Space.Path
	dir := expandPath(a.Files, path)
	if a.spaceClones == nil {
		a.spaceClones = map[string]*spaceClone{}
	}
	if a.spaceClones[dir] != nil {
		return
	}
	run := &spaceClone{started: now, spoke: now, name: c.Space.Name, body: "into " + path + " · " + c.Space.Name + " is added once it is there"}
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Cloning " + c.Clone, Body: run.body, Info: true,
		Progress: &core.NoticeProgress{Running: true, Started: now, Line: "Connecting", Cancel: core.CancelSpaceClone{Path: dir}}}})
	run.notice = a.State.Notices[len(a.State.Notices)-1].ID
	ctx, cancel := context.WithCancel(context.Background())
	run.cancel = cancel
	a.spaceClones[dir] = run
	var mains []string
	for _, sp := range a.State.Spaces {
		if !sp.NoGit && sp.Path != "" {
			mains = append(mains, expandPath(a.Files, sp.Path))
		}
	}
	actor := cmp.Or(a.actor, analytics.Bento)
	a.background(func() {
		var res gitdiff.CloneResult
		if err := a.cloneRoom(path, dir); err != nil {
			res.Err = err
		} else if _, err := a.Files.Lstat(dir); err == nil {
			res.Err = analytics.NewFailure(path+" is there already: nothing was cloned over it", func(u *reportpb.Usage) { u.NewSpace.Clone.Failed.FolderExists++ })
		} else if err := a.Files.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			res.Err = err
		} else {
			w := &linesOf{line: func(line string, rewrite bool) { a.spaceCloneTold(run, line, rewrite) }}
			res = a.runClone(ctx, gitdiff.CloneRun{URL: c.Clone, Dir: dir, Out: w, Lenders: a.cloneLenders(c.Clone, mains)})
			if res.Err != nil && !res.Cancelled && len(res.Lent) > 0 && ctx.Err() == nil && !res.Left && nothingAt(a.Files, dir) {
				res = a.runClone(ctx, gitdiff.CloneRun{URL: c.Clone, Dir: dir, Out: w})
			}
		}
		a.post(func() {
			defer a.acting(actor)()
			cancel()
			now := a.now()
			delete(a.spaceClones, dir)
			run.mu.Lock()
			out := strings.TrimSpace(run.output.String())
			run.mu.Unlock()
			if res.Err != nil {
				body := "Nothing was added."
				if res.Left {
					body += " Its folder is left at " + path + "."
				}
				title := "Couldn't clone " + c.Clone
				if res.Cancelled {
					title = "Clone cancelled"
				} else {
					reason, _, why := cloneReason(out, res.Err)
					if reason != "" {
						body = fullStop(reason) + " " + body
					}
					a.Analytics.Error(a.actorCtx(), analytics.WrapFailure(res.Err, why))
				}
				n := core.Notice{ID: run.notice, Title: title, Body: body,
					Progress: &core.NoticeProgress{Started: run.started, Ended: now, Output: out}}
				if !res.Left {
					n.Retry = c
				}
				a.apply(now, core.UpdateNotice{Notice: n})
				return
			}
			a.count(func(u *reportpb.Usage) { u.NewSpace.Clone.Ok++ })
			a.Analytics.Took(now.Sub(run.started), func(t *reportpb.Timings) *reportpb.Spread { return t.Clone })
			_ = a.Dispatch(now, core.DismissNotice{ID: run.notice})
			a.addCreatedSpace(now, c, "Cloned "+c.Clone+" · "+strings.TrimPrefix(clonedNote(a.Files, path, now.Sub(run.started), res), "Cloned "))
		})
	})
}

func (a *App) runClone(ctx context.Context, run gitdiff.CloneRun) gitdiff.CloneResult {
	if a.RunClone != nil {
		return a.RunClone(ctx, run)
	}
	return gitdiff.RunClone(a.Files, ctx, run)
}

func (a *App) cloneRoom(path, dir string) error {
	err, ok := answersIn("looking at where a clone goes", folderLookFor, func() error {
		_, err := a.Files.Lstat(dir)
		return err
	})
	switch {
	case !ok:
		return folderSilent(path)
	case err == nil || errors.Is(err, os.ErrNotExist):
		return nil
	}
	return fmt.Errorf("reading %s: %w", path, pathless(err))
}

func (a *App) cloneLenders(link string, mains []string) []string {
	target, gh := a.parseRemote(link)
	same := func(u string) bool {
		if strings.TrimSuffix(strings.TrimSuffix(u, "/"), ".git") == strings.TrimSuffix(strings.TrimSuffix(link, "/"), ".git") {
			return true
		}
		r, err := a.parseRemote(u)
		return gh == nil && err == nil && sameRepo(r, target)
	}
	var out []string
	for _, dir := range mains {
		c, err := a.gitAt(dir).Config(context.Background())
		if err != nil {
			continue
		}
		if slices.ContainsFunc(c.Remotes, func(r git.Remote) bool { return same(r.FetchURL) }) {
			out = append(out, dir)
		}
	}
	return out
}

func (a *App) spaceCloneTold(run *spaceClone, line string, rewrite bool) {
	run.mu.Lock()
	run.line = line
	if !rewrite {
		run.output.WriteString(line + "\n")
	}
	post := !run.posted
	run.posted = true
	run.mu.Unlock()
	if !post {
		return
	}
	a.post(func() {
		run.spoke, run.silent = a.now(), false
		n, ok := a.notice(run.notice)
		if !ok || n.Progress == nil || !n.Progress.Running {
			return
		}
		n.Body = run.body
		run.mu.Lock()
		run.posted = false
		p := *n.Progress
		p.Line = run.line
		run.mu.Unlock()
		n.Progress = &p
		a.apply(a.now(), core.UpdateNotice{Notice: n})
	})
}

func (a *App) cancelSpaceClone(path string) {
	if run := a.spaceClones[path]; run != nil && run.cancel != nil {
		run.cancel()
	}
}

func (a *App) addCreatedSpace(now time.Time, c core.CreateSpace, note string) {
	root := filepath.Clean(expandPath(a.Files, c.Space.Path))
	if _, adding := a.State.FolderAdding(root); adding {
		return
	}
	a.apply(now, core.SetAddingFolder{Path: root, On: true})
	actor := cmp.Or(a.actor, analytics.Bento)
	balloon := a.sayAdding(c, root)
	ended := func() {
		a.apply(a.now(), core.SetAddingFolder{Path: root})
		balloon()
	}
	typed := tildePath(a.Files, root)
	a.background(func() {
		at, err := a.folderForSpace(typed, root, c.MakeFolder)
		a.post(func() {
			defer a.acting(actor)()
			if err != nil {
				if err.Error() == core.FolderSilent(typed) {
					a.spaceSettingsSilent(root)
				}
				ended()
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Couldn't add " + c.Space.Name, Body: errSentence(err), Retry: c}})
				a.Analytics.Error(a.actorCtx(), analytics.WrapFailure(err, func(u *reportpb.Usage) { u.NewSpace.AddFailed.Other++ }))
				return
			}
			c.Space.NoGit, c.Space.Branch = !at.Git, at.Branch
			add := folderAdd{at: at.FolderAt, cmd: c.Space, second: c.Second, cloned: strings.TrimSpace(c.Clone) != ""}
			if _, wt, held := a.folderHeld(add); held {
				ended()
				a.apply(a.now(), core.OpenWorktree{ID: wt.ID})
				return
			}
			a.fillCreatedFolder(root, c, note, func(said []string) {
				defer a.acting(actor)()
				ended()
				a.addSpaceAsked(a.now(), c, add, said)
			})
		})
	})
}

func (a *App) fillCreatedFolder(root string, c core.CreateSpace, note string, then func(said []string)) {
	a.background(func() {
		var said []string
		if note != "" {
			said = append(said, note)
		}
		said = append(said, writeStartLike(a.Files, root, c.Files)...)
		local := a.askGitLocal(root)
		a.post(func() {
			if local.there {
				spacefile.SetLocal(root, spacefile.Local{Verdict: local.verdict, Store: a.localStore(root)})
			}
			if c.Space.FirstSheet == "" {
				then(said)
				return
			}
			a.giveProjectAgent(root, func() { then(said) })
		})
	})
}

func (a *App) sayAdding(c core.CreateSpace, root string) (ended func()) {
	if c.InPlace {
		return func() {}
	}
	var shown core.ID
	over := false
	began := a.now()
	a.onLoopIn(core.AddingSaid, func() {
		if over {
			return
		}
		a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Adding " + c.Space.Name, Body: "Reading " + tildePath(a.Files, root) + "…", Info: true,
			Progress: &core.NoticeProgress{Running: true, Started: began}}})
		shown = a.State.Notices[len(a.State.Notices)-1].ID
	})
	return func() {
		over = true
		if shown != "" {
			_ = a.Dispatch(a.now(), core.DismissNotice{ID: shown})
		}
	}
}

func (a *App) addSpaceAsked(now time.Time, c core.CreateSpace, add folderAdd, said []string) {
	opens := c.Space.FirstSheet == "" && !c.Space.NoTab
	add.cmd.NoTab = true
	placed, err := a.addFolder(now, add)
	if err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't add " + c.Space.Name, Body: strings.Join(append(said, errSentence(err)), "\n"), Retry: c}})
		a.Analytics.Error(a.actorCtx(), err)
		return
	}
	if placed.there {
		return
	}
	sp := placed.space
	a.beingAdded = sp.ID
	for _, cmd := range c.Then {
		if err := a.Dispatch(now, core.ForSpace(cmd, sp.ID)); err != nil {
			said = append(said, "Not set: "+errSentence(err))
		}
	}
	a.beingAdded = ""
	if c.Trusted {
		if err := a.Dispatch(now, core.SetRepoTrust{SpaceID: sp.ID, Trusted: true, Asker: core.TrustByHand, Via: core.TrustViaNewSpace}); err != nil {
			said = append(said, "Not set: "+errSentence(err))
		}
	}
	if cur, ok := a.State.Space(sp.ID); ok {
		sp = cur
	}
	if opens && len(sp.Worktrees) > 0 {
		a.apply(now, core.NewTab{WorktreeID: sp.Worktrees[0].ID, Kind: core.PaneAgent})
	}
	if c.Space.FirstSheet != "" && len(said) == 0 {
		return
	}
	said = append([]string{runsInWords(sp.Sandbox)}, said...)
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Added " + sp.Name, Body: strings.Join(said, "\n"), Info: true, SpacePath: sp.Path, Until: now.Add(DoneCreateFor)}})
}

func runsInWords(sb core.Sandbox) string {
	switch {
	case !sb.On():
		return "Its agents run on your Mac, with no sandbox."
	case sb.Type == core.SandboxMac:
		return "Its agents run in the Mac sandbox."
	case sb.Type == core.SandboxVM:
		return "Its agents run in the Private VM."
	}
	return "Its agents run in " + sb.Type.Name() + "."
}

func (a *App) SpaceYMLFile(path string) ([]byte, error) {
	b, err := a.Files.ReadFile(expandPath(a.Files, path))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errors.New(path + " isn't there")
		}
		return nil, err
	}
	if _, err := spacefile.Parse(spacefile.Project.Rel(), b); err != nil {
		return nil, fmt.Errorf("%s doesn't read: %s", path, spacefile.ProblemOf(err).Detail())
	}
	return b, nil
}

func writeStartLike(fsys files.FS, root string, f core.SpaceTexts) []string {
	var said []string
	for _, l := range []spacefile.Layer{spacefile.Project, spacefile.Mine} {
		text := f.Team
		if l == spacefile.Mine {
			text = f.Mine
		}
		if text == nil {
			continue
		}
		path := filepath.Join(root, l.Rel())
		there, err := spacefile.ExistsIn(fsys, root, path)
		if there {
			said = append(said, l.Rel()+" is there already: "+f.From+"'s wasn't copied over it")
			continue
		}
		if err == nil {
			err = spacefile.EnsureGitignore(fsys, root)
		}
		if err == nil {
			w := fsys
			if l == spacefile.Project {
				w = spacefile.Carried(fsys)
			}
			err = spacefile.WriteIn(w, root, path, text)
		}
		if err != nil {
			said = append(said, "Couldn't write "+l.Rel()+": "+strings.TrimSuffix(saveWords(err), ".")+".")
		}
	}
	return said
}

func (a *App) SpaceTexts(root string) (team, mine []byte, err error) {
	dir := expandPath(a.Files, root)
	read := func(l spacefile.Layer) ([]byte, error) {
		path := spacefile.LayerPath(a.Files, dir, l)
		if path == "" {
			return nil, nil
		}
		b, err := a.Files.ReadFile(path)
		switch {
		case errors.Is(err, os.ErrNotExist):
			return nil, nil
		case err != nil:
			return nil, err
		case b == nil:
			b = []byte{}
		}
		return b, nil
	}
	if team, err = read(spacefile.Project); err != nil {
		return nil, nil, err
	}
	mine, err = read(spacefile.Mine)
	return team, mine, err
}

func (a *App) DraftConfig(team, mine []byte) (spaceconfig.Config, error) {
	cfg := spaceconfig.Config{Agent: spaceconfig.DefaultAgent, Project: spaceconfig.DefaultAgent}
	f, err := spacefile.FromText(team, mine)
	if err != nil {
		return cfg, &spaceconfig.FileError{Path: fileErrorPath(err), Msg: fileErrorMsg(err)}
	}
	if f.Found {
		fileConfig(&cfg, f)
	}
	return cfg, nil
}

func nothingAt(fsys files.FS, p string) bool {
	_, err := fsys.Lstat(p)
	return errors.Is(err, os.ErrNotExist)
}
