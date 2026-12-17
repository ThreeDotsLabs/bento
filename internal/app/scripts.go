package app

import (
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

func canonRepo(fsys files.FS, path string) string {
	if path == "" {
		return ""
	}
	p := expandPath(fsys, path)
	if abs, err := files.Abs(fsys, p); err == nil {
		p = abs
	}
	if real, err := fsys.EvalSymlinks(p); err == nil {
		p = real
	}
	return core.RepoKey(p)
}

func (a *App) settleRepoKeys(now time.Time) {
	st := a.State.Sandboxing
	keys := []string{}
	for _, c := range st.Scripts {
		keys = append(keys, c.Repo)
	}
	for _, r := range st.Refused {
		keys = append(keys, r.Repo)
	}
	for _, t := range st.TrustedRepos {
		keys = append(keys, t.Repo)
	}
	for _, r := range st.Records {
		keys = append(keys, r.Repo)
	}
	for k := range st.Dismissed {
		keys = append(keys, k)
	}
	paths := slices.Clone(keys)
	for _, sp := range a.State.Spaces {
		paths = append(paths, sp.Path)
	}
	canon := canonRepos(a.Files, paths)
	for _, sp := range a.State.Spaces {
		if repo := canon[sp.Path]; repo != "" && repo != sp.RepoPath {
			a.apply(now, core.SetSpaceRepo{SpaceID: sp.ID, Repo: repo})
		}
	}
	moves := map[string]string{}
	for _, k := range keys {
		if to := canon[k]; to != k {
			moves[k] = to
		}
	}
	if len(moves) > 0 {
		a.apply(now, core.MoveRepoKeys{Moves: moves})
	}
}

func canonRepos(fsys files.FS, paths []string) map[string]string {
	paths = slices.Compact(slices.Sorted(slices.Values(paths)))
	repos := make([]string, len(paths))
	sideBySide("looking up the repositories' paths", len(paths), func(i int) {
		repos[i] = canonRepo(fsys, paths[i])
	})
	canon := make(map[string]string, len(paths))
	for i, p := range paths {
		canon[p] = repos[i]
	}
	return canon
}

func scriptsOf(fsys files.FS, sp core.Space) []core.Script {
	return scriptsIn(fsys, sp, nil)
}

func scriptsIn(fsys files.FS, sp core.Space, ahead *spaceAhead) []core.Script {
	f, err := ahead.spaceFile(fsys, expandPath(fsys, sp.Path))
	if err != nil {
		return nil
	}
	return f.Scripts()
}

func (a *App) settleTrust(now time.Time, sp core.Space, team []byte) {
	for _, t := range a.State.Sandboxing.TrustedRepos {
		if t.Repo == sp.Repo() {
			f, err := spacefile.FromText(team, nil)
			if err != nil {
				return
			}
			a.apply(now, core.SettleRepoTrust{Repo: sp.Repo(), Scripts: f.Scripts()})
			return
		}
	}
}

func (a *App) scriptAllowed(sp core.Space, sc core.Script) bool {
	if sc.Mine {
		return true
	}
	if _, ok := a.State.Sandboxing.Allows(sp.Repo(), sc.Kind, sc.Text); ok {
		return true
	}
	return a.ranOnce[sp.Repo()+"\x00"+sc.Hash()]
}

func (a *App) withScript(now time.Time, sp core.Space, sc core.Script, where string, wt core.ID, then func(now time.Time, run bool)) core.ID {
	switch {
	case sc.Text == "":
		then(now, false)
		return ""
	case a.scriptAllowed(sp, sc):
		then(now, true)
		return ""
	case a.State.Sandboxing.Refusal(sp.Repo(), sc.Kind, sc.Text).Never:
		then(now, false)
		return ""
	}
	for _, ask := range a.State.ScriptAsks {
		if ask.PaneID == "" && ask.Repo == sp.Repo() && ask.Script.Hash() == sc.Hash() && ask.Where == where {
			a.scriptWaits[ask.ID] = append(a.scriptWaits[ask.ID], then)
			return ask.ID
		}
	}
	n := len(a.State.ScriptAsks)
	a.apply(now, core.AskScript{Ask: core.ScriptAsk{SpaceID: sp.ID, Repo: sp.Repo(), Script: sc, Where: where, WorktreeID: wt}})
	if len(a.State.ScriptAsks) == n {
		then(now, false)
		return ""
	}
	id := a.State.ScriptAsks[len(a.State.ScriptAsks)-1].ID
	a.scriptWaits[id] = append(a.scriptWaits[id], then)
	return id
}

func scriptMoved(now, asked string) bool { return now != "" && now != asked }

func (a *App) askAgain(now time.Time, sp core.Space, title, script string, again func()) {
	if a.askingAgain {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: title, Body: "Its " + script + " script kept changing while bento asked about it. Try again.", SpacePath: sp.Path}})
		return
	}
	a.askingAgain = true
	defer func() { a.askingAgain = false }()
	again()
}

func (a *App) scriptAnswered(now time.Time, ev core.ScriptAnswered) {
	if ev.Answer == core.RunOnce && ev.Ask.Script.Kind == core.ScriptAccountKey {
		a.ranOnce[ev.Ask.Repo+"\x00"+ev.Ask.Script.Hash()] = true
	}
	waits := a.scriptWaits[ev.Ask.ID]
	delete(a.scriptWaits, ev.Ask.ID)
	for _, then := range waits {
		then(now, ev.Answer.Runs())
	}
}
