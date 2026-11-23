package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func (a *App) readTeam(now time.Time, sp core.Space) (told bool) {
	root := expandPath(a.Files, sp.Path)
	rel := spacefile.Project.Rel()
	b, err := a.Files.ReadFile(filepath.Join(root, rel))
	switch {
	case errors.Is(err, os.ErrNotExist):
		b = nil
	case err != nil:
		return false
	}
	if b != nil {
		if _, err := spacefile.Parse(rel, b); err != nil {
			return false
		}
	}
	values := spacesettings.TeamValues(b)
	team := sp.Team
	if team.Applied != nil && maps.Equal(values, team.Applied) && len(team.Waiting) == 0 {
		a.holdTeam(sp)
		return false
	}
	own := spacefile.OwnWrites(root)
	if team.Applied != nil && len(own) > 0 {
		team.Applied = maps.Clone(team.Applied)
		for k, v := range own {
			if spacefile.SameValue(values[k], v) {
				if v == "" {
					delete(team.Applied, k)
				} else {
					team.Applied[k] = v
				}
				team.Waiting = slices.DeleteFunc(slices.Clone(team.Waiting), func(c core.TeamChange) bool { return c.Key == k })
			}
			spacefile.ForgetOwn(root, k)
		}
	}
	news := team.Applied != nil && teamNews(team, values)
	next, waiting, applied := spacesettings.Pull(team, values, teamAround(a.Files, root, b), core.TeamCommit{}, now)
	newWaits := slices.ContainsFunc(waiting, func(c core.TeamChange) bool {
		return !slices.ContainsFunc(sp.Team.Waiting, func(w core.TeamChange) bool { return w.Key == c.Key && spacefile.SameValue(w.Now, c.Now) })
	})
	a.apply(now, core.SetTeamSettings{SpaceID: sp.ID, Values: next, Waiting: waiting, Applied: applied})
	if sp, ok := a.State.Space(sp.ID); ok {
		a.holdTeam(sp)
	}
	told = len(applied) > 0 || newWaits
	n, asking := len(applied)+len(waiting), len(core.TeamSettings{Waiting: waiting}.Asking())
	if !news {
		if told {
			a.teamNotice(now, sp, core.TeamCommit{}, n, asking)
		}
		return told
	}
	a.background(func() {
		from := a.teamCommit(root, rel)
		a.post(func() {
			if _, ok := a.State.Space(sp.ID); !ok {
				return
			}
			a.apply(a.now(), core.SetTeamChangesFrom{SpaceID: sp.ID, At: now, From: from})
			if told {
				a.teamNotice(a.now(), sp, from, n, asking)
			}
		})
	})
	return told
}

func teamNews(t core.TeamSettings, values map[string]string) bool {
	for _, c := range spacesettings.Diff(t.Applied, values) {
		if !slices.ContainsFunc(t.Waiting, func(w core.TeamChange) bool { return w.Key == c.Key && spacefile.SameValue(w.Now, c.Now) }) {
			return true
		}
	}
	return false
}

func teamAround(fsys files.FS, root string, team []byte) spacesettings.Around {
	mine, err := fsys.ReadFile(filepath.Join(root, spacefile.Mine.Rel()))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return spacesettings.Around{SandboxTypo: true}
	}
	f, err := spacefile.FromText(team, mine)
	if err != nil {
		return spacesettings.Around{SandboxTypo: true}
	}
	return spacesettings.Around{Mine: spacesettings.TeamValues(mine), SandboxTypo: f.SandboxTypo() != nil}
}

func (a *App) holdTeam(sp core.Space) {
	spacefile.Hold(expandPath(a.Files, sp.Path), sp.Team.Held())
}

func (a *App) teamChanged(now time.Time, id core.ID) {
	sp, ok := a.State.Space(id)
	if !ok {
		return
	}
	a.holdTeam(sp)
}

func (a *App) teamAllowed(now time.Time, ev core.TeamChangesAllowed) {
	sp, ok := a.State.Space(ev.SpaceID)
	if !ok {
		return
	}
	a.holdTeam(sp)
	f, err := spacefile.Read(a.Files, expandPath(a.Files, sp.Path))
	if err != nil {
		return
	}
	var allow []core.Script
	for _, sc := range f.Scripts() {
		if sc.Mine {
			continue
		}
		for _, c := range ev.Changes {
			if c.Script && (sc.Key == c.Key || spacefile.MatchPath(c.Key, sc.Key)) {
				allow = append(allow, sc)
			}
		}
	}
	if len(allow) > 0 {
		a.apply(now, core.AllowScripts{Repo: sp.Repo(), Scripts: allow})
	}
	if err := a.loadSpaceFile(now, sp.ID); err != nil {
		a.apply(now, unreadNotice(sp, err))
	}
}

func (a *App) teamAnswerUndone(now time.Time, ev core.TeamAnswerUndone) {
	sp, ok := a.State.Space(ev.SpaceID)
	if !ok {
		return
	}
	a.holdTeam(sp)
	if ev.Allowed {
		if f, err := spacefile.ReadRaw(a.Files, expandPath(a.Files, sp.Path)); err == nil {
			for _, sc := range f.Scripts() {
				if sc.Mine {
					continue
				}
				for _, c := range ev.Changes {
					if c.Script && (sc.Key == c.Key || spacefile.MatchPath(c.Key, sc.Key)) {
						a.apply(now, core.StopAllowingScript{Repo: sp.Repo(), Hash: sc.Hash()})
					}
				}
			}
		}
	}
	if err := a.loadSpaceFile(now, sp.ID); err != nil {
		a.apply(now, unreadNotice(sp, err))
	}
}

func (a *App) teamCommit(root, rel string) core.TeamCommit {
	if !worktree.GitAt(a.Files, root) {
		return core.TeamCommit{}
	}
	r := a.gitAt(root)
	ctx := context.Background()
	if st, err := r.Status(ctx, git.StatusOptions{}); err == nil {
		for _, f := range st.Files {
			if f.Path == rel {
				return core.TeamCommit{Subject: "not committed"}
			}
		}
	}
	log, err := r.Log(ctx, git.LogQuery{Paths: []string{rel}, Limit: 1})
	if err != nil || len(log) == 0 {
		return core.TeamCommit{}
	}
	c := log[0]
	return core.TeamCommit{By: c.Author.Name, Hash: c.Short, Subject: c.Subject, When: c.Author.When}
}

func (a *App) teamNotice(now time.Time, sp core.Space, from core.TeamCommit, n, waiting int) {
	title := sp.Name + "'s team settings changed"
	body := plural(n, "change", "changes")
	if waiting > 0 {
		body += fmt.Sprintf(" · %d wait for you", waiting)
	}
	if w := TeamFromWords(from); w != "" {
		body += " · from " + w
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{Kind: core.TeamNoticeKind, Title: title, Body: body, SpaceID: sp.ID, SpacePath: sp.Path, Info: waiting == 0}})
}

func TeamFromWords(c core.TeamCommit) string {
	switch {
	case c.Subject == "not committed" && c.Hash == "":
		return "a change not committed"
	case c.Hash == "":
		return ""
	case c.By == "":
		return c.Hash + " “" + c.Subject + "”"
	}
	return c.By + "'s " + c.Hash + " “" + c.Subject + "”"
}
