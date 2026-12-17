package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type placeKind int

const (
	placeFree placeKind = iota
	placeBranch
	placeTaken
	placeUnseen
)

type placeLook struct {
	kind         placeKind
	what         string
	beside       string
	held         string
	branchAt     string
	besideBranch string
}

func (a *App) noRepoYet(repo string) bool {
	_, err := a.Files.Lstat(filepath.Join(repo, ".git"))
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, remenv.ErrOutside)
}

func (a *App) lookAtPlace(ctx context.Context, repo, path, branch string, form placeForm) (placeLook, error) {
	list, err := a.gitAt(repo).List(ctx)
	if err != nil {
		if a.noRepoYet(repo) {
			return placeLook{kind: placeFree}, nil
		}
		return placeLook{}, err
	}
	if at := branchFolderIn(list, branch, form); at != "" {
		return placeLook{kind: placeBranch, branchAt: at}, nil
	}
	name := filepath.Base(core.PlacePath(repo))
	look := placeLook{kind: placeTaken, what: "is taken by something that isn't a worktree of " + name}
	held := a.heldIn(list, branch, form)
	registered := false
	for _, w := range list {
		if !a.samePlaceAs(path, w.Path) {
			continue
		}
		registered = true
		switch {
		case w.Branch == branch && !w.Main:
			return placeLook{kind: placeBranch, held: held}, nil
		case w.Branch != "":
			look.what = "holds a worktree of " + name + " on " + w.Branch
		default:
			look.what = "holds a worktree of " + name + " on no branch"
		}
	}
	look.held = held
	if held != "" {
		look.besideBranch = a.freeBranchBeside(repo, branch, list)
	}
	seen := true
	if !registered {
		_, err := a.Files.Lstat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			look.kind, look.what = placeFree, ""
			return look, nil
		case errors.Is(err, remenv.ErrOutside):
			look.kind, look.what, seen = placeUnseen, "", false
		case err != nil:
			return placeLook{}, err
		}
	}
	look.beside, err = a.freeBeside(path, list, seen)
	return look, err
}

func (a *App) freeBranchBeside(repo, branch string, list []git.WorktreeInfo) string {
	for n := 2; n < 100; n++ {
		b := branch + "-" + strconv.Itoa(n)
		if slices.ContainsFunc(list, func(w git.WorktreeInfo) bool { return w.Branch == b }) || a.branchThere(repo, b) {
			continue
		}
		return b
	}
	return branch + "-100"
}

type placeForm func(listed string) string

func asListed(p string) string { return p }

func remEnvForm(h core.ID) placeForm {
	return func(p string) string { return remenv.ListedPath(string(h), p) }
}

func branchFolderIn(list []git.WorktreeInfo, branch string, form placeForm) string {
	for _, w := range list {
		if w.Branch == branch && !w.Main {
			return form(w.Path)
		}
	}
	return ""
}

func (a *App) heldIn(list []git.WorktreeInfo, branch string, form placeForm) string {
	for _, w := range list {
		if w.Branch != "" {
			continue
		}
		at := form(w.Path)
		folder := core.PlacePath(at)
		k, err := worktree.HeadOf(a.Files, a.gitAt(at), at)
		if err == nil && k.Branch == branch && (k.HeldBy == "rebase" || k.HeldBy == "bisect") {
			return "is held by a " + k.HeldBy + " open in " + folder
		}
	}
	return ""
}

func (a *App) samePlaceAs(p, listed string) bool {
	if samePath(a.Files, p, listed) || filepath.Clean(core.PlacePath(p)) == filepath.Clean(core.PlacePath(listed)) {
		return true
	}
	return filepath.Base(p) == filepath.Base(listed) && samePath(a.Files, filepath.Dir(p), filepath.Dir(listed))
}

func (a *App) freeBeside(path string, list []git.WorktreeInfo, seen bool) (string, error) {
	for n := 2; n < 100; n++ {
		p := path + "-" + strconv.Itoa(n)
		registered := false
		for _, w := range list {
			registered = registered || a.samePlaceAs(p, w.Path)
		}
		if registered {
			continue
		}
		if !seen {
			return p, nil
		}
		_, err := a.Files.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, remenv.ErrOutside) {
			return p, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("no free folder beside %s", path)
}

func takenBesideWords(path, place, agent string, look placeLook) string {
	return core.PlacePath(path) + " on " + place + " " + look.what + ": " + agent + "'s worktree is made at " + core.PlacePath(look.beside) + "."
}

func (a *App) takenThere(main string, settings worktree.Settings, branch, agent string) placeRows {
	at, err := worktree.Place(settings.Home, main, settings.Path, branch)
	if err != nil {
		return placeRows{}
	}
	return a.takenAt(main, at, branch, core.ThisMac, agent, asListed)
}

type placeRows struct {
	taken, held, branchAt, listErr string
	besideBranch                   string
}

func (a *App) takenAt(repo, at, branch, place, agent string, form placeForm) placeRows {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	look, err := a.lookAtPlace(ctx, repo, at, branch, form)
	if err != nil {
		line, _ := gitLine("", err)
		return placeRows{listErr: cmp.Or(line, err.Error())}
	}
	r := placeRows{branchAt: look.branchAt}
	if look.held != "" {
		r.held = heldWords(branch, place, agent, look.held, look.besideBranch)
	}
	switch look.kind {
	case placeTaken:
		r.taken = takenBesideWords(at, place, agent, look)
	case placeUnseen:
		r.taken = unseenWords(at, place, agent, look.beside)
	}
	r.besideBranch = look.besideBranch
	return r
}

func (a *App) takeInBranchFolder(space core.ID, branch, path string) {
	sp, ok := a.State.Space(space)
	if !ok || path == "" {
		return
	}
	for _, wt := range sp.Worktrees {
		if filepath.Clean(core.PlacePath(wt.Path)) == filepath.Clean(core.PlacePath(path)) {
			return
		}
	}
	a.adoptWorktree(a.now(), space, branch, path, "")
}

func (a *App) branchFolderAt(repo, branch string, form placeForm) string {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	list, err := a.gitAt(repo).List(ctx)
	if err != nil {
		return ""
	}
	return branchFolderIn(list, branch, form)
}

func heldWords(branch, place, agent, held, beside string) string {
	return branch + " " + held + " on " + place + ": " + agent + " moves on a new branch beside it, " + cmp.Or(beside, branch+"-2") + "."
}

func (a *App) movePlace(ctx context.Context, run *createRun, dir string, opts *worktree.CreateOptions) (worktree.CreateResult, bool) {
	if !run.moves || opts.Path != "" {
		return worktree.CreateResult{}, false
	}
	at, err := worktree.Place(opts.Settings.Home, dir, opts.Settings.Path, opts.Branch)
	if err != nil {
		return worktree.CreateResult{}, false
	}
	path, _, res, ended := a.movePlaceAt(ctx, dir, at, opts.Branch, core.ThisMac, asListed)
	opts.Path = path
	return res, ended
}

func (a *App) movePlaceAt(ctx context.Context, repo, at, branch, place string, form placeForm) (path string, unseen bool, res worktree.CreateResult, ended bool) {
	look, err := a.lookAtPlace(ctx, repo, at, branch, form)
	switch {
	case err != nil:
		err = fmt.Errorf("bento couldn't read %s on %s (%w): nothing was moved", core.PlacePath(at), place, err)
		return "", false, worktree.CreateResult{Err: err, Stop: worktree.StopOther, Output: err.Error()}, true
	case look.kind == placeTaken:
		return look.beside, false, worktree.CreateResult{}, false
	}
	return "", look.kind == placeUnseen, worktree.CreateResult{}, false
}

func gitWontWriteOver(err error, wt string) bool {
	return err != nil && strings.Contains(err.Error(), "/"+filepath.Base(wt)+"' already exists")
}

func unseenWords(path, place, agent, beside string) string {
	p := core.PlacePath(path)
	return place + " · " + p + ": bento's server there can't look at a folder it hasn't made. If something is at " + p + ", " + agent + "'s worktree is made beside it, at " + core.PlacePath(beside) + "."
}

func madeBesideWords(asked, made, place string) string {
	return "Something is at " + core.PlacePath(asked) + " on " + place + ": its worktree was made beside it, at " + core.PlacePath(made) + "."
}
