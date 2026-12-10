package ui

import (
	"encoding/json"
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) rowField(gtx layout.Context, x *uiview.RowView, f uiview.ParamField) layout.Dimensions {
	if x.KindW > 0 && x.R != nil && !core.IsGitHubMarkdown(x.It.Kind, f.Key) {
		mono := f.Key == core.TabParamCommand || f.Key == core.RunParamCommand || f.Key == core.GitParamMessage
		return u.LookPlainText(gtx, x.Card, x.It, x.R, f.Key, x.Id+":"+f.Key, mono)
	}
	ed, editable := u.FieldOf(x.Card, x.It, x.R, f.Key, f.Multi)
	if core.IsGitHubMarkdown(x.It.Kind, f.Key) {
		return u.GithubRowField(gtx, x.Card, x.It, x.R, x.Id+":"+f.Key, f, ed, editable)
	}
	return u.ParamRow(gtx, x.Id+":"+f.Key, f, ed, editable, x.Wide)
}

func spaceFileOf(it core.ApprovalItem) (rel, old, next string) {
	rel = spacefile.Project.Rel()
	if it.Param("file") == "mine" {
		rel = spacefile.Mine.Rel()
	}
	return rel, it.Param(core.SpaceFileParamOld), it.Param("content")
}

type spaceFileRead struct {
	rel, old, next string
	fd             gitdiff.FileDiff
	diffed         bool
	was, now       spacefile.Config
	err            error
}

func (u *UI) spaceFileOfRow(it core.ApprovalItem) *spaceFileRead {
	rel, old, next := spaceFileOf(it)
	if u.spaceFiles == nil {
		u.spaceFiles = map[core.ID]*spaceFileRead{}
	}
	r, ok := u.spaceFiles[it.ID]
	if ok && r.rel == rel && r.old == old && r.next == next {
		return r
	}
	r = &spaceFileRead{rel: rel, old: old, next: next}
	r.fd, r.diffed = gitdiff.DiffTexts(rel, old, next)
	r.was, _ = spacefile.Parse(rel, []byte(old))
	r.now, r.err = spacefile.Parse(rel, []byte(next))
	u.spaceFiles[it.ID] = r
	return r
}

var spaceFileSections = []rowSection{
	{name: "diff", opened: true, full: func(u *UI, gtx layout.Context, x *uiview.RowView) layout.Dimensions {
		f := u.spaceFileOfRow(x.It)
		rel, next, fd := f.rel, f.next, f.fd
		if !f.diffed {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "the two texts are too far apart to compare here: the new text is the whole file")
			return u.Area(x.Id+":diff", l.Layout)(gtx)
		}
		diff := func(gtx layout.Context) layout.Dimensions {
			u.NoteDrawn(x.Card.ID, x.It.ID, "content", next)
			return u.cardDiffOf(x.Id+":diff").layout(u, gtx, x.Id+":diff", rel, fd, next)
		}
		if x.KindW > 0 {
			return diff(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 4}.Layout(gtx, u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, rel+" · "+shipview.TextDiffStat(fd)).Layout)
			}),
			layout.Rigid(diff),
		)
	}},
	{name: "commands", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		f := u.spaceFileOfRow(x.It)
		was, now, err := f.was, f.now, f.err
		if err != nil {
			return []uiview.MergeLine{uiview.WarnLine("parse", "Commands", "the new text doesn't read: "+err.Error())}
		}
		var lines []uiview.MergeLine
		say := func(id, name, before, after, what string) {
			switch {
			case before == after && after == "":
			case before == after:
				lines = append(lines, uiview.FactLine(id, name, after+" · "+what+", as before"))
			case after == "":
				lines = append(lines, uiview.FactLine(id, name, "none from now on (was "+before+")"))
			default:
				line := uiview.WarnLine(id, name, after+" · "+what)
				if before != "" {
					line.Text += " (was " + before + ")"
				}
				lines = append(lines, line)
			}
		}
		say("agent", "Agent", was.Agent.Command, now.Agent.Command, "the space's agents start with it")
		say("create", "On create", was.Worktree.OnCreate, now.Worktree.OnCreate, "runs on your Mac in each new worktree")
		say("remove", "On remove", was.Worktree.OnRemove, now.Worktree.OnRemove, "runs on your Mac before a worktree is removed")
		if len(lines) == 0 {
			return []uiview.MergeLine{uiview.OkLine("none", "Commands", "it names no command: nothing of it runs on your Mac")}
		}
		return lines
	}},
	{name: "sandbox", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		f := u.spaceFileOfRow(x.It)
		was, now, err := f.was, f.now, f.err
		if err != nil {
			return nil
		}
		var lines []uiview.MergeLine
		if keys := spacefile.ChangedKeys(was.Sandbox, now.Sandbox); len(keys) > 0 {
			before, _ := shipview.RunsInWords(was.Sandbox, false)
			after, amber := shipview.RunsInWords(now.Sandbox, false)
			line := uiview.FactLine("sandbox", "Sandbox", "changes "+strings.Join(keys, ", ")+": "+before+" → "+after)
			if amber || len(sandbox.Loosenings(now.Sandbox, "")) > len(sandbox.Loosenings(was.Sandbox, "")) {
				line = uiview.WarnLine("sandbox", "Sandbox", line.Text)
			}
			lines = append(lines, line)
		} else {
			lines = append(lines, uiview.OkLine("sandbox", "Sandbox", "as it was"))
		}
		gone, came := secretNames(was.Sandbox), secretNames(now.Sandbox)
		var added, removed []string
		for _, n := range came {
			if !slices.Contains(gone, n) {
				added = append(added, n)
			}
		}
		for _, n := range gone {
			if !slices.Contains(came, n) {
				removed = append(removed, n)
			}
		}
		switch {
		case len(added) > 0 || len(removed) > 0:
			var parts []string
			if len(added) > 0 {
				parts = append(parts, "gives the sandbox "+uiview.AndWords(added))
			}
			if len(removed) > 0 {
				parts = append(parts, "takes away "+uiview.AndWords(removed))
			}
			lines = append(lines, uiview.WarnLine("secrets", "Secrets", strings.Join(parts, "; ")))
		case len(came) > 0:
			lines = append(lines, uiview.FactLine("secrets", "Secrets", uiview.AndWords(came)+", as before"))
		default:
			lines = append(lines, uiview.OkLine("secrets", "Secrets", "none"))
		}
		return lines
	}},
}

func secretNames(sb core.Sandbox) []string {
	out := make([]string, 0, len(sb.Secrets))
	for _, s := range sb.Secrets {
		out = append(out, s.Name)
	}
	return out
}

var reviewRuleSections = []rowSection{
	{name: "files", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		p := x.It.Param
		if glob := p("pattern"); glob != "" {
			return []uiview.MergeLine{u.patternFilesLine(x.It, glob)}
		}
		rule := review.Rule(p("rule"))
		var found []string
		for _, path := range u.ChangeFiles() {
			if s, ok := u.openScores()[path]; ok && (s.Fold == rule || slices.Contains(s.Lowered, rule)) {
				found = append(found, path)
			}
		}
		if len(found) == 0 {
			return []uiview.MergeLine{uiview.FactLine("files", "Files", "in every space; none of the files in the change that is open is one the "+string(rule)+" rule finds")}
		}
		return []uiview.MergeLine{uiview.FactLine("files", "Files", "in every space; in the change that is open, "+kit.Plural(len(found), "file", "files")+" rank differently: "+someOf(found, "file", "files"))}
	}},
}

func (u *UI) openScores() map[string]review.Score {
	wt, ok := u.state.ActiveWorktree()
	if !ok || u.changes == nil {
		return nil
	}
	ins, _ := u.changes.Insights(wt.ID)
	return ins.Scores
}

func (u *UI) patternFilesLine(it core.ApprovalItem, glob string) uiview.MergeLine {
	sp, ok := u.state.Space(core.ID(it.Param("space")))
	if !ok || u.ReviewSrc == nil {
		return uiview.FactLine("files", "Files", glob+": its files are counted in "+kit.CmpOr(sp.Name, "its space"))
	}
	m, read := u.ReviewSrc.PatternMatches(sp.Path, glob)
	switch {
	case !read:
		return uiview.FactLine("files", "Files", "counting the files "+glob+" names…")
	case m.Count == 0:
		return uiview.FactLine("files", "Files", glob+" names no tracked file of "+sp.Name+" now")
	}
	what := "rank as " + it.Param("is")
	if it.Param("remove") == "true" {
		what = "rank as they would without it"
	}
	return uiview.FactLine("files", "Files", kit.Plural(m.Count, "tracked file", "tracked files")+" of "+sp.Name+" "+what+": "+someOf(m.First, "file", "files"))
}

func movedPaths(it core.ApprovalItem) []string {
	var paths []string
	_ = json.Unmarshal([]byte(it.Param("paths")), &paths)
	return paths
}

func (u *UI) movedFileLines(x *uiview.RowView) []uiview.MergeLine {
	paths := movedPaths(x.It)
	wt := core.ID(x.It.Param("worktree"))
	var ch gitdiff.Changes
	if u.changes != nil {
		ch, _ = u.changes.Changes(wt)
	}
	stat := map[string]string{}
	for _, f := range ch.Files {
		stat[f.Path] = changeKindWord(f.Kind)
		if f.Added >= 0 && f.Deleted >= 0 {
			stat[f.Path] += " · +" + core.Thousands(f.Added) + " −" + core.Thousands(f.Deleted)
		}
	}
	const listed = 6
	lines := make([]uiview.MergeLine, 0, min(len(paths), listed)+1)
	for i, p := range paths {
		if i == listed {
			lines = append(lines, uiview.FactLine("more", "", "and "+kit.Plural(len(paths)-listed, "more file", "more files")))
			break
		}
		lines = append(lines, uiview.MergeLine{Id: "file:" + uiview.Itoa(i), Name: "", Text: p + " · " + kit.CmpOr(stat[p], "its change is read…"), State: forge.StepInfo})
	}
	return lines
}

func changeKindWord(k gitdiff.Kind) string {
	switch k {
	case gitdiff.Added:
		return "added"
	case gitdiff.Deleted:
		return "deleted"
	case gitdiff.Renamed:
		return "renamed"
	case gitdiff.Untracked:
		return "new, untracked"
	case gitdiff.Unmerged:
		return "unmerged"
	}
	return "changed"
}

func (u *UI) movedFiles(gtx layout.Context, x *uiview.RowView) layout.Dimensions {
	paths := movedPaths(x.It)
	wt := core.ID(x.It.Param("worktree"))
	rows := make([]layout.FlexChild, 0, len(paths))
	for i, p := range paths {
		i, p := i, p
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			fd, ok := gitdiff.FileDiff{}, false
			if u.changes != nil {
				fd, ok = u.changes.Diff(wt, p)
			}
			return layout.Inset{Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						head := p
						if ok {
							head += " · " + shipview.TextDiffStat(fd)
						}
						return layout.Inset{Bottom: 2}.Layout(gtx, u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, head).Layout)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !ok {
							return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "reading its change…").Layout(gtx)
						}
						return u.cardDiffOf(x.Id+":file:"+uiview.Itoa(i)).layout(u, gtx, x.Id+":file:"+uiview.Itoa(i), p, fd, "")
					}),
				)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}
