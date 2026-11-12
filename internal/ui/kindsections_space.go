package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) rowField(gtx layout.Context, x *rowView, f paramField) layout.Dimensions {
	ed, editable := u.fieldOf(x.card, x.it, x.r, f.key, f.multi)
	if core.IsGitHubMarkdown(x.it.Kind, f.key) {
		return u.githubRowField(gtx, x.card, x.it, x.r, x.id+":"+f.key, f, ed, editable)
	}
	return u.paramRow(gtx, x.id+":"+f.key, f, ed, editable, x.wide)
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
	{name: "diff", full: func(u *UI, gtx layout.Context, x *rowView) layout.Dimensions {
		f := u.spaceFileOfRow(x.it)
		rel, next, fd := f.rel, f.next, f.fd
		if !f.diffed {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "the two texts are too far apart to compare here: the new text is the whole file")
			return u.area(x.id+":diff", l.Layout)(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 4}.Layout(gtx, u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, rel+" · "+textDiffStat(fd)).Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				u.noteDrawn(x.card.ID, x.it.ID, "content", next)
				return u.cardDiffOf(x.id+":diff").layout(u, gtx, x.id+":diff", rel, fd, next)
			}),
		)
	}},
	{name: "commands", lines: func(u *UI, x *rowView) []mergeLine {
		f := u.spaceFileOfRow(x.it)
		was, now, err := f.was, f.now, f.err
		if err != nil {
			return []mergeLine{warnLine("parse", "Commands", "the new text doesn't read: "+err.Error())}
		}
		var lines []mergeLine
		say := func(id, name, before, after, what string) {
			switch {
			case before == after && after == "":
			case before == after:
				lines = append(lines, factLine(id, name, after+" · "+what+", as before"))
			case after == "":
				lines = append(lines, factLine(id, name, "none from now on (was "+before+")"))
			default:
				line := warnLine(id, name, after+" · "+what)
				if before != "" {
					line.text += " (was " + before + ")"
				}
				lines = append(lines, line)
			}
		}
		say("agent", "Agent", was.Agent.Command, now.Agent.Command, "the space's agents start with it")
		say("create", "On create", was.Worktree.OnCreate, now.Worktree.OnCreate, "runs on your Mac in each new worktree")
		say("remove", "On remove", was.Worktree.OnRemove, now.Worktree.OnRemove, "runs on your Mac before a worktree is removed")
		if len(lines) == 0 {
			return []mergeLine{okLine("none", "Commands", "it names no command: nothing of it runs on your Mac")}
		}
		return lines
	}},
	{name: "sandbox", lines: func(u *UI, x *rowView) []mergeLine {
		f := u.spaceFileOfRow(x.it)
		was, now, err := f.was, f.now, f.err
		if err != nil {
			return nil
		}
		var lines []mergeLine
		if keys := spacefile.ChangedKeys(was.Sandbox, now.Sandbox); len(keys) > 0 {
			before, _ := runsInWords(was.Sandbox, false)
			after, amber := runsInWords(now.Sandbox, false)
			line := factLine("sandbox", "Sandbox", "changes "+strings.Join(keys, ", ")+": "+before+" → "+after)
			if amber || len(sandbox.Loosenings(now.Sandbox, "")) > len(sandbox.Loosenings(was.Sandbox, "")) {
				line = warnLine("sandbox", "Sandbox", line.text)
			}
			lines = append(lines, line)
		} else {
			lines = append(lines, okLine("sandbox", "Sandbox", "as it was"))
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
				parts = append(parts, "gives the sandbox "+andWords(added))
			}
			if len(removed) > 0 {
				parts = append(parts, "takes away "+andWords(removed))
			}
			lines = append(lines, warnLine("secrets", "Secrets", strings.Join(parts, "; ")))
		case len(came) > 0:
			lines = append(lines, factLine("secrets", "Secrets", andWords(came)+", as before"))
		default:
			lines = append(lines, okLine("secrets", "Secrets", "none"))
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
	{name: "files", lines: func(u *UI, x *rowView) []mergeLine {
		p := x.it.Param
		if glob := p("pattern"); glob != "" {
			return []mergeLine{u.patternFilesLine(x.it, glob)}
		}
		rule := review.Rule(p("rule"))
		var found []string
		for _, path := range u.changeFiles() {
			if s, ok := u.openScores()[path]; ok && (s.Fold == rule || slices.Contains(s.Lowered, rule)) {
				found = append(found, path)
			}
		}
		if len(found) == 0 {
			return []mergeLine{factLine("files", "Files", "in every space; none of the files in the change that is open is one the "+string(rule)+" rule finds")}
		}
		return []mergeLine{factLine("files", "Files", "in every space; in the change that is open, "+plural(len(found), "file", "files")+" rank differently: "+someOf(found, "file", "files"))}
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

func (u *UI) patternFilesLine(it core.ApprovalItem, glob string) mergeLine {
	sp, ok := u.state.Space(core.ID(it.Param("space")))
	if !ok || u.reviewSrc == nil {
		return factLine("files", "Files", glob+": its files are counted in "+cmpOr(sp.Name, "its space"))
	}
	m, read := u.reviewSrc.PatternMatches(sp.Path, glob)
	switch {
	case !read:
		return factLine("files", "Files", "counting the files "+glob+" names…")
	case m.Count == 0:
		return factLine("files", "Files", glob+" names no tracked file of "+sp.Name+" now")
	}
	what := "rank as " + it.Param("is")
	if it.Param("remove") == "true" {
		what = "rank as they would without it"
	}
	return factLine("files", "Files", plural(m.Count, "tracked file", "tracked files")+" of "+sp.Name+" "+what+": "+someOf(m.First, "file", "files"))
}

func movedPaths(it core.ApprovalItem) []string {
	var paths []string
	_ = json.Unmarshal([]byte(it.Param("paths")), &paths)
	return paths
}

func (u *UI) movedFileLines(x *rowView) []mergeLine {
	paths := movedPaths(x.it)
	wt := core.ID(x.it.Param("worktree"))
	var ch gitdiff.Changes
	if u.changes != nil {
		ch, _ = u.changes.Changes(wt)
	}
	stat := map[string]string{}
	for _, f := range ch.Files {
		stat[f.Path] = changeKindWord(f.Kind)
		if f.Added >= 0 && f.Deleted >= 0 {
			stat[f.Path] += fmt.Sprintf(" · +%d −%d", f.Added, f.Deleted)
		}
	}
	const listed = 6
	lines := make([]mergeLine, 0, min(len(paths), listed)+1)
	for i, p := range paths {
		if i == listed {
			lines = append(lines, factLine("more", "", "and "+plural(len(paths)-listed, "more file", "more files")))
			break
		}
		lines = append(lines, mergeLine{id: "file:" + itoa(i), name: "", text: p + " · " + cmpOr(stat[p], "its change is read…"), state: github.StepInfo})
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

func (u *UI) movedFiles(gtx layout.Context, x *rowView) layout.Dimensions {
	paths := movedPaths(x.it)
	wt := core.ID(x.it.Param("worktree"))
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
							head += " · " + textDiffStat(fd)
						}
						return layout.Inset{Bottom: 2}.Layout(gtx, u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, head).Layout)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !ok {
							return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "reading its change…").Layout(gtx)
						}
						return u.cardDiffOf(x.id+":file:"+itoa(i)).layout(u, gtx, x.id+":file:"+itoa(i), p, fd, "")
					}),
				)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}
