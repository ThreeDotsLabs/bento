package app

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type teamFiles struct {
	unread bool
	gone   bool
	typo   bool
	text   []byte
	values map[string]string
}

func readTeamFiles(fsys files.FS, root string) teamFiles {
	rel := spacefile.Project.Rel()
	gone := false
	b, err := spacefile.ReadIn(fsys, root, filepath.Join(root, rel))
	switch {
	case errors.Is(err, os.ErrNotExist):
		b = nil
		_, err := fsys.Stat(root)
		gone = errors.Is(err, os.ErrNotExist)
	case err != nil:
		return teamFiles{unread: true}
	}
	typo := false
	if b != nil {
		c, err := spacefile.Parse(rel, b)
		if err != nil {
			return teamFiles{unread: true}
		}
		typo = slices.ContainsFunc(c.Unknown, func(u spacefile.Unknown) bool { return strings.HasPrefix(u.Key, "sandbox.") })
	}
	return teamFiles{text: b, values: spacesettings.PullValues(b), typo: typo, gone: gone}
}

type spaceFolderGone struct{ path string }

func (e spaceFolderGone) Error() string { return "the folder is gone: " + e.path }

func (a *App) settleTeam(now time.Time, sp core.Space, read teamFiles) (told bool) {
	if read.unread {
		return false
	}
	judge := a.teamJudge(sp)
	if judge.Trusted && read.typo {
		return false
	}
	root := expandPath(a.Files, sp.Path)
	rel := spacefile.Project.Rel()
	values := read.values
	team := sp.Team
	var allow []core.RecordedValue
	for k, v := range spacefile.OwnWrites(root) {
		if _, ok := values[k]; ok == (v != "") && (v == "" || spacefile.SameValue(values[k], v)) {
			if team.Applied != nil {
				team.Applied = maps.Clone(team.Applied)
				if v == "" {
					delete(team.Applied, k)
				} else {
					team.Applied[k] = values[k]
				}
			}
			team.Waiting = slices.DeleteFunc(slices.Clone(team.Waiting), func(c core.TeamChange) bool { return c.Key == k })
			h := spacesettings.ValueHash(k, values[k])
			if !judge.Record.Allows(k, h) {
				allow = append(allow, core.RecordedValue{Key: k, Hash: h, Why: core.AllowedAsWritten, At: now})
			}
		}
		spacefile.ForgetOwn(root, k)
	}
	if len(allow) > 0 {
		judge.Record = withAllowed(judge.Record, sp.Repo(), allow)
	}
	if read.text == nil {
		values = map[string]string{}
	}
	stored := sp.Team.Applied != nil && maps.Equal(sp.Team.Applied, team.Applied)
	if stored && len(allow) == 0 && maps.Equal(values, team.Applied) && len(team.Waiting) == 0 && a.teamStillAllowed(judge, team.Applied) {
		a.holdTeam(sp)
		return false
	}
	news := team.Applied != nil && teamNews(team, values)
	next, waiting, applied, tighter := spacesettings.Pull(team, values, judge, core.TeamCommit{}, now)
	if read.text == nil {
		next, waiting, applied, tighter = map[string]string{}, nil, nil, nil
		for k, v := range team.Applied {
			applied = append(applied, core.TeamChange{Key: k, Label: spacesettings.Name(k), Was: v, Hash: spacesettings.ValueHash(k, ""), At: now})
		}
		if team.Applied == nil {
			applied = nil
		}
	}
	allow = append(allow, tighter...)
	newWaits := slices.ContainsFunc(waiting, func(c core.TeamChange) bool {
		return !slices.ContainsFunc(sp.Team.Waiting, func(w core.TeamChange) bool { return w.Key == c.Key && spacefile.SameValue(w.Now, c.Now) })
	})
	why := ""
	switch pending := (core.TeamSettings{Waiting: waiting}); {
	case len(pending.Asking()) == 0:
	case pending.InUseWithoutRecord():
		why = core.TeamWaitsNoRecord
	case judge.Record == nil:
		why = core.TeamWaitsNew
	}
	a.apply(now, core.SetTeamSettings{SpaceID: sp.ID, Values: next, Waiting: waiting, Applied: applied, Allow: allow, Why: why})
	if sp, ok := a.State.Space(sp.ID); ok {
		a.holdTeam(sp)
	}
	told = len(applied) > 0 || newWaits
	n, asking := len(applied)+len(waiting), len(core.TeamSettings{Waiting: waiting}.Asking())
	if why == core.TeamWaitsNoRecord && a.State.Sandboxing.RecordsSince.IsZero() {
		told = false
	}
	quiet := judge.Trusted
	var rec *core.RepoRecord
	if judge.Record != nil {
		r := *judge.Record
		rec = &r
	}
	if !news {
		if told && !quiet {
			a.teamNotice(now, sp, core.TeamCommit{}, n, asking, rec, why)
		}
		return told
	}
	a.background(func() {
		from := a.teamCommit(root, rel)
		a.post(func() {
			cur, ok := a.State.Space(sp.ID)
			if !ok {
				return
			}
			a.apply(a.now(), core.SetTeamChangesFrom{SpaceID: sp.ID, At: now, From: from})
			if told && !quiet && !a.State.Sandboxing.RepoTrusted(cur.Repo()) {
				a.teamNotice(a.now(), sp, from, n, asking, rec, why)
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

func (a *App) teamJudge(sp core.Space) spacesettings.Judge {
	repo := sp.Repo()
	st := a.State.Sandboxing
	var rec *core.RepoRecord
	if r := st.Record(repo); r != nil {
		c := *r
		c.Values = slices.Clone(r.Values)
		rec = &c
	}
	return spacesettings.Judge{Record: rec, Trusted: rec.Trusted(), KeepsInUse: spacesettings.KeepsInUse(rec), Script: func(kind core.ScriptKind, text string) bool {
		_, ok := st.Allows(repo, kind, text)
		return ok
	}}
}

func withAllowed(rec *core.RepoRecord, repo string, vals []core.RecordedValue) *core.RepoRecord {
	out := core.RepoRecord{Repo: repo}
	if rec != nil {
		out = *rec
		out.Values = slices.Clone(rec.Values)
	}
	out.Values = append(out.Values, vals...)
	return &out
}

func (a *App) teamStillAllowed(j spacesettings.Judge, inUse map[string]string) bool {
	for k, v := range inUse {
		if !j.InUse(k, v) {
			return false
		}
	}
	return true
}

func (a *App) holdTeam(sp core.Space) {
	spacefile.Hold(expandPath(a.Files, sp.Path), sp.Team.Held(), sp.Team.Applied)
}

func (a *App) teamChanged(now time.Time, id core.ID) {
	sp, ok := a.State.Space(id)
	if !ok {
		return
	}
	a.holdTeam(sp)
	a.goOnAnswered(now)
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
			if sc.Key == c.Key || spacefile.MatchPath(c.Key, sc.Key) {
				allow = append(allow, sc)
			}
		}
	}
	if len(allow) > 0 {
		a.apply(now, core.AllowScripts{Repo: sp.Repo(), Scripts: allow})
	}
	if sp.UnseenCommand != "" && slices.ContainsFunc(allow, func(sc core.Script) bool {
		return sc.Kind == core.ScriptAgent && strings.TrimSpace(sc.Text) == sp.UnseenCommand
	}) {
		a.apply(now, core.HoldAgentCommand{SpaceID: sp.ID})
	}
	if err := a.loadSpaceFile(now, sp.ID); err != nil {
		a.apply(now, unreadNotice(sp, err))
	}
}

func (a *App) teamTakenOut(now time.Time, ev core.TeamTakenOut) {
	sp, ok := a.State.Space(ev.SpaceID)
	if !ok {
		return
	}
	a.holdTeam(sp)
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
					if sc.Key == c.Key || spacefile.MatchPath(c.Key, sc.Key) {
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

func (a *App) teamNotice(now time.Time, sp core.Space, from core.TeamCommit, n, waiting int, rec *core.RepoRecord, why string) {
	title := sp.Name + "'s space.yml changed"
	var body string
	switch {
	case waiting > 0 && why == core.TeamWaitsNoRecord:
		title = (&core.FileWaits{Space: sp.Name}).Error()
		body = core.FileInUseWords(waiting)
	case waiting > 0 && (rec == nil || rec.Answered.IsZero()):
		title = (&core.FileWaits{Space: sp.Name}).Error()
		body = core.FileWaitsWords(waiting)
	case waiting > 0:
		body = "Agents start with what you allowed until you answer."
		if at := rec.LastAllowed(); !at.IsZero() {
			body = "Agents start with what you allowed " + onDayWords(now, at) + " until you answer."
		}
	default:
		body = plural(n, "change", "changes") + " in use"
		if w := TeamFromWords(from); w != "" {
			body += " · from " + w
		}
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{Kind: core.TeamNoticeKind, Title: title, Body: oswords.Say(body), SpaceID: sp.ID, SpacePath: sp.Path, Info: waiting == 0}})
}

func onDayWords(now, t time.Time) string {
	if y, m, d := now.Local().Date(); t.Local().Year() == y && t.Local().Month() == m && t.Local().Day() == d {
		return "today"
	}
	return "on " + t.Local().Format("2 Jan")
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

func (a *App) repoTrustChanged(now time.Time, ev core.RepoTrustChanged) {
	var ids []core.ID
	for i := range a.State.Spaces {
		if sp := &a.State.Spaces[i]; sp.Path != "" && sp.Repo() == ev.Repo {
			ids = append(ids, sp.ID)
		}
	}
	for _, id := range ids {
		sp, ok := a.State.Space(id)
		if !ok {
			continue
		}
		a.holdTeam(sp)
		if err := a.loadSpaceFile(now, sp.ID); err != nil {
			a.apply(now, unreadNotice(sp, err))
		}
		if ev.Trusted {
			for _, n := range a.State.Notices {
				if n.Kind == core.TeamNoticeKind && n.SpaceID == sp.ID {
					a.apply(now, core.DismissNotice{ID: n.ID})
				}
			}
		}
	}
}

func (a *App) trustScripts(now time.Time, sp core.Space, f spacefile.File) {
	if !a.State.Sandboxing.RepoTrusted(sp.Repo()) {
		return
	}
	var allow []core.Script
	for _, sc := range f.Scripts() {
		if sc.Mine {
			continue
		}
		if _, ok := a.State.Sandboxing.Allows(sp.Repo(), sc.Kind, sc.Text); !ok {
			allow = append(allow, sc)
		}
	}
	if len(allow) > 0 {
		a.apply(now, core.AllowScripts{Repo: sp.Repo(), Scripts: allow})
	}
}
