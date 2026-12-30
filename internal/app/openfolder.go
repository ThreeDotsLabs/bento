package app

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
)

type OpenAnswer = agent.OpenReply

type placed struct {
	space    core.Space
	worktree core.Worktree
	there    bool
	err      error
}

func (a *App) OpenFolder(now time.Time, dir string, behind bool, done func(OpenAnswer)) {
	dir = filepath.Clean(dir)
	a.placeFolder(dir, core.FirstSheetCommand, func(p placed) {
		switch {
		case errors.Is(p.err, errHomeNoProject) || errors.Is(p.err, errFolderGone):
			done(OpenAnswer{Line: errSentence(p.err), Code: 1})
		case p.err != nil:
			name := dir
			if p.space.Name != "" {
				name = p.space.Name
			}
			done(OpenAnswer{Line: "Couldn't add " + name + ": " + errSentence(p.err), Code: 1})
		case p.there:
			done(OpenAnswer{Line: heldPlaceLine(p.space, p.worktree, behind)})
		default:
			a.count(func(u *reportpb.Usage) { u.NewSpace.ProjectFrom.Command++ })
			line := "Added " + p.space.Name + " to bento."
			if behind {
				line = "Added " + p.space.Name + " to bento, behind the dialog that's open there."
			}
			done(OpenAnswer{Line: line})
		}
	})
}

func (a *App) placeFolder(dir string, sheet core.FirstSheet, done func(placed)) {
	if dir == filepath.Clean(a.homeDir()) {
		done(placed{err: errHomeNoProject})
		return
	}
	if sp, wt, ok := a.State.FolderInside(core.FolderAt{Path: dir, Git: true}, a.expand); ok {
		done(a.folderInFront(sp, wt))
		return
	}
	seen := a.newSpaceSeen()
	a.background(func() {
		f, err := a.readNewSpaceFacts(context.Background(), dir, dir, seen)
		at := f.At()
		if err == nil && f.Inside != "" {
			f, err = a.readNewSpaceFacts(context.Background(), f.Inside, f.Inside, seen)
			at.Git = f.Git
		}
		if err == nil && f.Create {
			err = goneFolder{folderNotThere(tildePath(a.Files, dir))}
		}
		a.post(func() {
			switch sp, wt, held := a.State.FolderInside(at, a.expand); {
			case err != nil:
				done(placed{err: err})
			case held:
				done(a.folderInFront(sp, wt))
			default:
				a.giveProjectAgent(f.Root, func() { done(a.placeFolderFacts(f, sheet)) })
			}
		})
	})
}

var errFolderGone = errors.New("the folder isn't there")

type goneFolder struct{ error }

func (g goneFolder) Unwrap() error      { return g.error }
func (goneFolder) Is(target error) bool { return target == errFolderGone }

var errHomeNoProject = errors.New(core.HomeNoProject)

func (a *App) folderInFront(sp core.Space, wt core.Worktree) placed {
	a.apply(a.now(), core.OpenWorktree{ID: wt.ID})
	return placed{space: sp, worktree: wt, there: true}
}

func (a *App) placeFolderFacts(f core.NewSpaceFacts, sheet core.FirstSheet) placed {
	name := filepath.Base(f.Root)
	got, err := a.addFolder(a.now(), folderAdd{at: f.At(),
		cmd: core.NewSpace{Name: name, Path: f.Root, Branch: f.Branch, NoGit: !f.Git, Sandbox: f.Sandbox, SandboxForProject: f.ForProject, FirstSheet: sheet}})
	if err != nil {
		a.Analytics.Error(a.actorCtx(), err)
		return placed{space: core.Space{Name: name}, err: err}
	}
	return placed{space: got.space, worktree: got.worktree, there: got.there}
}

func (a *App) giveProjectAgent(root string, then func()) {
	give := func(ran core.AgentKind) {
		pick := a.State.ProjectAgent(ran)
		if !pick.Known() {
			a.whenSignInsKnown(signInsLookFor, func() {
				a.writeProjectAgent(root, a.State.AgentForNone(a.agentSignedIn), then)
			})
			return
		}
		if pick.Why == core.AgentPickLone && a.State.Settings.NewSpaceAgent == "" {
			a.apply(a.now(), core.SetNewSpaceAgent{Word: pick.Word})
		}
		a.writeProjectAgent(root, pick, then)
	}
	a.whenAgentsFoundIn(agentsLookFor, func() {
		ran := a.State.RanThere(root)
		if ran != "" || a.State.ProjectAgent("").Why == core.AgentPickLone {
			give(ran)
			return
		}
		a.background(func() {
			ran, _ := answersIn("reading what ran in a folder", ownHistoryFor, func() core.AgentKind { return a.lastRanIn(root) })
			a.post(func() { give(ran) })
		})
	})
}

func (a *App) agentSignedIn(word string) bool {
	id, ok := a.signInOf(word)
	return ok && a.SignInProblem(id) == "" && a.SignInLooked(id)
}

func (a *App) signInOf(word string) (core.ID, bool) {
	kind := a.State.AgentWordKind(word)
	if own, ok := core.OwnProviderSignIn(kind); ok {
		return own, true
	}
	acc, ok := a.State.DefaultAccount(kind)
	return acc.ID, ok
}

const signInsLookEvery = 50 * time.Millisecond

func (a *App) whenSignInsKnown(limit time.Duration, then func()) {
	known := true
	for _, word := range a.State.InstalledBuiltIns() {
		if id, ok := a.signInOf(word); ok {
			a.SignInProblem(id)
			known = known && a.SignInLooked(id)
		}
	}
	if known || limit <= 0 {
		then()
		return
	}
	a.onLoopIn(signInsLookEvery, func() { a.whenSignInsKnown(limit-signInsLookEvery, then) })
}

func heldPlaceLine(sp core.Space, wt core.Worktree, behind bool) string {
	if behind {
		return heldPlaceName(sp, wt) + " is in bento already, behind the dialog that's open there."
	}
	return heldPlaceName(sp, wt) + " is in bento already. Its window is in front."
}

func heldPlaceName(sp core.Space, wt core.Worktree) string {
	if len(sp.Worktrees) > 0 && sp.Worktrees[0].ID == wt.ID {
		return sp.Name
	}
	return wt.DisplayName()
}

func (a *App) writeProjectAgent(path string, pick core.AgentPick, then func()) {
	if !pick.Known() {
		then()
		return
	}
	dir := expandPath(a.Files, path)
	a.background(func() {
		type filed struct {
			cfg spaceconfig.Config
			err error
		}
		read, ok := answersIn("reading a new space's files", folderLookFor, func() filed {
			cfg, err := filedConfig(a.Files, dir)
			return filed{cfg, err}
		})
		if !ok {
			read.err = errors.New(core.FolderSilent(path))
		}
		cfg, err := read.cfg, read.err
		a.post(func() {
			if err != nil {
				a.agentNotSaved(path, spaceReadWords(err))
			} else if c := a.newSpaceCommandOf(pick, cfg); c != "" {
				if err := a.saveSpaceConfig(core.SpaceConfigSaveRequested{Path: path, Command: c, CommandOnly: true}); err != nil {
					a.agentNotSaved(path, spaceWriteWords(a.State.PlaceNameOfPath(path), dir, err)+". Agents use them until the app restarts.")
				}
			}
			then()
		})
	})
}

func (a *App) agentNotSaved(path, why string) {
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Space settings not saved", Body: why, SpacePath: path}})
}
