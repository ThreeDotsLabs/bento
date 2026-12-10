package ui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const removeAskListed = 6

func (u *UI) RemoveWorktree(sp core.Space, wt core.Worktree) {
	if len(sp.Worktrees) == 1 || wt.Removing {
		return
	}
	if u.state.RemEnvGone(wt) {
		u.askRemoveFromBento([]core.Worktree{wt})
		return
	}
	u.CloseWorktrees([]core.Worktree{wt}, core.RemoveWorktree{ID: wt.ID, Undoable: true})
}

func (u *UI) pollRemoveAsk() {
	ask := u.state.RemoveAsk
	if ask == nil || u.dialog.kind != uiview.DialogNone {
		return
	}
	wt, ok := u.WorktreeByID(ask.WorktreeID)
	u.sink.Push(core.AnswerRemoveAsk{ID: ask.ID, Unshown: !ok || wt.Removing})
	if !ok || wt.Removing {
		return
	}
	place := u.state.WorktreePlace(wt)
	spec := removeQuestion(*ask, wt, removeWhere{place: u.state.PlaceName(wt.RemEnv), folder: place.FolderThere(cmp.Or(ask.Path, wt.Path)), inIt: u.removeInIt(wt)})
	spec.Closes = core.EndRemoveAsk{ID: ask.ID}
	u.OpenConfirm(spec)
	if ask.BranchSet {
		u.dialog.deleteBranch.Value = ask.DeleteBranch
	}
}

type removeWhere struct {
	place  string
	folder string
	inIt   []string
}

func (u *UI) removeInIt(wt core.Worktree) []string {
	var out []string
	for _, t := range wt.Tabs {
		for _, p := range t.Panes {
			parts := []string{string(p.Kind)}
			if ag, ok := u.state.AgentForPane(p.ID); ok {
				parts = []string{ag.Name}
				if t.Title != "" {
					parts = append(parts, t.Title)
				}
				parts = append(parts, agentDoes(ag.Status))
			} else if t.Title != "" {
				parts = append(parts, t.Title)
			}
			out = append(out, strings.Join(parts, " · "))
		}
	}
	return out
}

func agentDoes(s core.Status) string {
	switch s {
	case core.Blocked:
		return "waits for your answer"
	case core.Working:
		return "works"
	case core.Interrupted:
		return "was cut off"
	}
	return "idle"
}

func removeQuestion(ask core.RemoveAsk, wt core.Worktree, at removeWhere) (spec uiview.ConfirmSpec) {
	defer func() { spec = withLastTry(ask, withLock(ask, spec)) }()
	name := wt.DisplayName()
	onPlace := name + " on " + at.place
	spec = uiview.ConfirmSpec{
		Title:      fmt.Sprintf("Remove %s and lose its work?", onPlace),
		Message:    "This can't be undone.",
		Action:     "Remove " + onPlace,
		Cmd:        core.RemoveWorktree{ID: wt.ID, Force: true, KeepDefaults: true, Answered: ask.ID},
		Branch:     true,
		BranchName: wt.Branch,
	}
	if wt.Branch == "" || wt.Branch == "HEAD" {
		spec.BranchName = name
	}
	spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "folder", Kind: "Folder", Lines: []string{at.folder}, LineIds: []string{"folder:path"}})
	if len(at.inIt) > 0 {
		lines, ids := askLines("open", at.inIt, func(s string) string { return s })
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "in-it", Kind: "In it", Lines: lines, LineIds: ids, Prose: true})
	}
	onBranch := wt.Branch != "" && wt.Branch != "HEAD" && !ask.NoBranch
	if ask.Gone {
		spec.Title = fmt.Sprintf("Remove %s?", onPlace)
		spec.Message = fmt.Sprintf("%s's folder on %s is gone (%s). Remove makes git forget it; nothing is left to set aside.", name, at.place, at.folder)
		spec.Action, spec.Safe = "Remove", true
		spec.Cmd = core.RemoveWorktree{ID: wt.ID, Force: true, KeepDefaults: true, Answered: ask.ID, DeleteBranch: ask.BranchSet && ask.DeleteBranch}
		spec.Branch, spec.BranchName = false, ""
		return spec
	}
	if ask.Unread != "" && ask.AsideRefused == "" {
		spec.Title = fmt.Sprintf("Remove %s?", onPlace)
		spec.Message = fmt.Sprintf("bento couldn't read what is in it: %s.", strings.TrimSuffix(ask.Unread, "."))
		spec.Action, spec.Safe = "Try Again", true
		spec.Cmd = core.RemoveWorktree{ID: wt.ID, KeepDefaults: true, Undoable: true}
		spec.Other, spec.OtherBeside = "Remove Anyway", true
		spec.OtherLine = unreadOutcome(ask.NoUndo, at.place)
		force := core.RemoveWorktree{ID: wt.ID, Force: true, KeepDefaults: true, Answered: ask.ID, DeleteBranch: ask.BranchSet && ask.DeleteBranch}
		spec.OtherCmdOf = func([]bool, string) core.Command { return force }
		spec.Branch, spec.BranchName = false, ""
		return spec
	}
	work := len(ask.Files) > 0 || len(ask.Own) > 0 || len(ask.Submodules) > 0 || ask.Open != ""
	if work {
		spec.Message = placeOutcome(ask.NoUndo, at.place)
		if ask.NoUndo == "" {
			spec.Title = fmt.Sprintf("Remove %s?", onPlace)
			spec.BranchUnder = "Restore brings it back with the files"
		}
	} else {
		spec.Cmd = core.RemoveWorktree{ID: wt.ID, KeepDefaults: true}
	}
	kept := !work && ask.KeepRefRefused == "" && (len(ask.Commits) == 0 || onBranch || ask.KeepRef != "")
	if kept {
		spec.Title = fmt.Sprintf("Remove %s?", onPlace)
		spec.Message = "Its tabs and agents will be closed and the checkout removed from disk."
		if ask.Hook != "" {
			spec.Message += fmt.Sprintf(" The space's on-remove script runs first (%s), so this can't be undone.", ask.Hook)
		} else if strings.HasSuffix(ask.NoUndo, "can't be undone") {
			spec.Message += " " + ask.NoUndo + "."
		} else if ask.NoUndo != "" {
			spec.Message += " It can't be set aside for Undo (" + ask.NoUndo + "), so this can't be undone."
		}
		switch n := len(ask.Commits); {
		case n == 0:
		case onBranch:
			spec.Message += " The commits below stay on its branch."
		case n == 1:
			spec.Message += " Its commit stays as " + ask.KeepRef + "."
		default:
			spec.Message += fmt.Sprintf(" Its %d commits stay as %s.", n, ask.KeepRef)
		}
		spec.Plain = ask.Hook == ""
		if ask.Hook == "" && ask.NoUndo == "" {
			spec.Cmd = core.RemoveWorktree{ID: wt.ID, KeepDefaults: true, Undoable: true, Confirmed: true}
		}
	}
	setAside := work && ask.NoUndo == "" && ask.AsideRefused == ""
	waits := ask.NoUndo == "" && ask.AsideRefused == "" && (setAside || kept && ask.Hook == "")
	keeps := ask.NoUndo == "" && ask.AsideRefused == ""
	held, gone := submoduleWaits, modulesWaits
	if !keeps {
		held = at.place + " can't keep the checkout (" + cmp.Or(ask.AsideRefused, ask.NoUndo) + "): commits no remote has, a stash or changed files in it are deleted with it."
		gone = "its repository is deleted with it."
	}
	subs, files := submoduleLines(ask.Submodules, ask.Files, held, gone)
	nested, files := nestedLines(files, keeps)
	if n := len(nested); n > 0 {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "nested", Kind: "Repositories of its own", Lost: !keeps, Lines: nested, LineIds: idsOf("nested", n)})
	}
	if n := len(files); n > 0 {
		lines, ids := askLines("file", files, statusPath)
		row := uiview.ConfirmRow{Id: "files", Kind: "Uncommitted", Lost: !setAside, Lines: lines, LineIds: ids}
		if setAside {
			row.What = counted(n, "uncommitted file", "uncommitted files") + " · " + verb(n, "waits", "wait") + " 7 days in bento's trash"
		}
		spec.Rows = append(spec.Rows, row)
	}
	if ask.KeepRefRefused != "" {
		row := uiview.ConfirmRow{Id: "commits", Kind: "Not in a branch", Lost: true, What: "Not kept as a ref: " + strings.TrimSuffix(ask.KeepRefRefused, ".")}
		if len(ask.Commits) > 0 {
			row.Lines, row.LineIds = askLines("commit", ask.Commits, func(s string) string { return s })
		} else {
			row.Name = "its commits no ref holds"
		}
		spec.Rows = append(spec.Rows, row)
	} else if n := len(ask.Commits); n > 0 {
		kind := "Not in a branch"
		if ask.Base != "" {
			kind = "Not in " + ask.Base
		}
		lines, ids := askLines("commit", ask.Commits, func(s string) string { return s })
		row := uiview.ConfirmRow{Id: "commits", Kind: kind, Lost: !onBranch && ask.KeepRef == "", Lines: lines, LineIds: ids}
		switch commits := counted(n, "commit", "commits"); {
		case onBranch:
			row.What = commits + " · " + verb(n, "stays", "stay") + " on " + wt.Branch
		case ask.KeepRef != "":
			row.What = commits + " · " + verb(n, "stays", "stay") + " as " + ask.KeepRef
		}
		spec.Rows = append(spec.Rows, row)
	}
	if n := len(subs); n > 0 {
		row := uiview.ConfirmRow{Id: "submodules", Kind: "Submodules", Lost: !waits, Lines: subs, LineIds: idsOf("submodule", n)}
		if waits {
			row.What = counted(n, "submodule", "submodules") + " · " + verb(n, "waits", "wait") + " 7 days in bento's trash"
		}
		spec.Rows = append(spec.Rows, row)
	}
	if ask.Open != "" {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "operation", Kind: "In progress", Lost: !keeps, Lines: []string{core.OpenWords(ask.Open, ask.Stash, keeps)}, LineIds: idsOf("operation", 1)})
	}
	if lines := ignoredLines(ask.Ignored, ask.Own, ask.IgnoredFiles); len(lines) > 0 {
		row := uiview.ConfirmRow{Id: "ignored", Kind: "Ignored by git", Lost: !waits, Lines: lines, LineIds: idsOf("ignored", len(lines))}
		if words, one := askIgnoredWords(ask); waits && words != "" {
			row.What = words + " · " + map[bool]string{true: "waits", false: "wait"}[one] + " 7 days in bento's trash"
		}
		spec.Rows = append(spec.Rows, row)
	}
	if ask.KeepRefRefused != "" && ask.AsideRefused == "" {
		spec.Title = fmt.Sprintf("Remove %s and lose its work?", onPlace)
		spec.Message = "bento couldn't keep its commits as a ref first, so they are deleted with it. This can't be undone."
		spec.Action, spec.Plain, spec.Safe = "Remove Anyway", false, false
		spec.Cmd = core.RemoveWorktree{ID: wt.ID, Force: true, KeepDefaults: true, Answered: ask.ID}
	}
	if ask.AsideRefused != "" {
		spec.Title = fmt.Sprintf("Remove %s?", onPlace)
		if work || len(ask.Commits) > 0 && !onBranch && ask.KeepRef == "" {
			spec.Title = fmt.Sprintf("Remove %s and lose its work?", onPlace)
		}
		spec.Message = fmt.Sprintf("%s can't set %s aside (%s): removing it can't be undone.", at.place, at.folder, ask.AsideRefused)
		spec.Action, spec.Plain, spec.Safe = "Remove Anyway", false, false
		spec.Cmd = core.RemoveWorktree{ID: wt.ID, Force: true, KeepDefaults: true, Answered: ask.ID}
	}
	return spec
}

func withLock(ask core.RemoveAsk, spec uiview.ConfirmSpec) uiview.ConfirmSpec {
	if ask.Lock == nil {
		return spec
	}
	row := uiview.ConfirmRow{Id: "locked", Kind: "Locked", Lines: []string{"git worktree lock: " + ask.Lock.LockWords()}, LineIds: []string{"locked:reason"}, Prose: true}
	pos := 1
	for pos < len(spec.Rows) && spec.Rows[pos].Id == "in-it" {
		pos++
	}
	spec.Rows = slices.Insert(spec.Rows, min(pos, len(spec.Rows)), row)
	if c, ok := spec.Cmd.(core.RemoveWorktree); ok {
		c.Unlocks = true
		spec.Cmd = c
	}
	if of := spec.OtherCmdOf; of != nil {
		spec.OtherCmdOf = func(ticks []bool, text string) core.Command {
			c := of(ticks, text)
			if r, ok := c.(core.RemoveWorktree); ok {
				r.Unlocks = true
				return r
			}
			return c
		}
	}
	return spec
}

func withLastTry(ask core.RemoveAsk, spec uiview.ConfirmSpec) uiview.ConfirmSpec {
	if ask.LastTry != "" {
		spec.Message = strings.TrimSpace(spec.Message + " The last try: " + ask.LastTry)
	}
	return spec
}

func nestedLines(files []string, kept bool) (lines, rest []string) {
	for _, f := range files {
		p, ok := strings.CutPrefix(f, "?? ")
		if !ok || !strings.HasSuffix(p, "/") {
			rest = append(rest, f)
			continue
		}
		end := "it waits 7 days with the rest"
		if !kept {
			end = "it is deleted with the checkout"
		}
		lines = append(lines, p+" · a repository of its own: git doesn't look into it; "+end)
	}
	return lines, rest
}

func submoduleLines(subs, files []string, held, gone string) (lines, rest []string) {
	seen := map[string]bool{}
	for _, sub := range subs {
		if seen[sub] {
			continue
		}
		seen[sub] = true
		lines = append(lines, sub+"/ · a submodule: bento doesn't look inside it. "+held)
	}
	for _, f := range files {
		p := statusPath(f)
		if name, ok := strings.CutSuffix(p, " (a submodule no longer checked out)"); ok {
			lines = append(lines, name+" · a submodule no longer checked out: "+gone)
			continue
		}
		rest = append(rest, f)
	}
	return lines, rest
}

const (
	submoduleWaits = "What only it holds (commits no remote has, a stash, changed files, the submodules inside it) waits 7 days in bento's trash with the rest."
	modulesWaits   = "its repository waits 7 days with the rest; bento doesn't look inside it."
)

func placeOutcome(noUndo, place string) string {
	switch {
	case noUndo == "":
		return "Its files wait 7 days in bento's trash on " + place + ": Restore brings them back."
	case strings.HasSuffix(noUndo, "can't be undone"):
		return noUndo + "."
	}
	return "It can't be set aside for Undo (" + noUndo + "): this can't be undone."
}

func unreadOutcome(noUndo, place string) string {
	switch {
	case noUndo == "":
		return "Remove Anyway sets it aside on " + place + ", with Undo."
	case strings.HasSuffix(noUndo, ": a removal there can't be undone"):
		return "Remove Anyway can't be undone: " + strings.TrimSuffix(noUndo, ": a removal there can't be undone") + "."
	case strings.HasSuffix(noUndo, "can't be undone"):
		return "Remove Anyway: " + noUndo + "."
	}
	return "Remove Anyway can't set it aside for Undo (" + noUndo + "): it can't be undone."
}

const ownNamed = 5

func ignoredLines(ignored, own []string, files int) []string {
	var named, said []string
	seen := map[string]bool{}
	for _, p := range own {
		if strings.Contains(p, " (") {
			said = append(said, p)
		} else {
			named = append(named, p)
		}
		seen[p] = true
	}
	for _, p := range ignored {
		if !seen[p] && core.LooksSecret(p) {
			named = append(named, p)
			seen[p] = true
		}
	}
	holds := func(dir string) bool {
		return strings.HasSuffix(dir, "/") && slices.ContainsFunc(append(slices.Clone(named), said...), func(p string) bool {
			return strings.HasPrefix(p, dir) || strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+" (")
		})
	}
	rest := 0
	for _, p := range ignored {
		if !seen[p] && !holds(p) {
			rest++
		}
	}
	var out []string
	for i, p := range named {
		if i == ownNamed {
			out = append(out, fmt.Sprintf("+%d more", len(named)-i))
			break
		}
		out = append(out, p)
	}
	out = append(out, said...)
	if rest > 0 {
		more := map[bool]string{true: "more ", false: ""}[len(out) > 0]
		line := more + "files git ignores"
		if files > 0 {
			line = fmt.Sprintf("%s %s", grouped(files), more+map[bool]string{true: "file git ignores", false: "files git ignores"}[files == 1])
		}
		out = append(out, line)
	}
	return out
}

func askIgnoredWords(ask core.RemoveAsk) (words string, one bool) {
	n, over, unknown, unread := 0, false, false, false
	seen := map[string]bool{}
	for _, p := range ask.Own {
		seen[p] = true
		_, said, ok := strings.Cut(p, " (")
		switch {
		case !ok:
			n++
		case strings.HasPrefix(said, "2,000+ files"):
			n, over = n+ownOverCap, true
		case strings.HasPrefix(said, "couldn't be read"):
			unread = true
		default:
			unknown = true
		}
	}
	rest, folders := 0, false
	for _, p := range ask.Ignored {
		if seen[p] || slices.ContainsFunc(ask.Own, func(o string) bool {
			return strings.HasSuffix(p, "/") && strings.HasPrefix(o, strings.TrimSuffix(p, "/"))
		}) {
			continue
		}
		rest++
		folders = folders || strings.HasSuffix(p, "/")
	}
	switch {
	case ask.IgnoredFiles > 0:
		n += ask.IgnoredFiles
	case folders:
		unknown = true
	default:
		n += rest
	}
	switch {
	case unread:
		return "files git ignores, some of them unread", false
	case unknown:
		return "files git ignores", false
	case over:
		return grouped(n) + "+ files git ignores", false
	case n == 0:
		return "", false
	}
	return counted(n, "file git ignores", "files git ignores"), n == 1
}

const ownOverCap = 2000

func idsOf(kind string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s:%d", kind, i)
	}
	return out
}

func askLines(kind string, lines []string, show func(string) string) (out, ids []string) {
	for i, l := range lines {
		if i == removeAskListed {
			out = append(out, fmt.Sprintf("and %d more", len(lines)-i))
			ids = append(ids, kind+":more")
			break
		}
		out = append(out, show(l))
		ids = append(ids, fmt.Sprintf("%s:%d", kind, i))
	}
	return out, ids
}

func statusPath(line string) string {
	if len(line) > 3 {
		line = line[3:]
	}
	if _, to, ok := strings.Cut(line, " -> "); ok {
		line = to
	}
	return strings.Trim(line, `"`)
}

func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func verb(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
