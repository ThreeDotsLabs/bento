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
	spec := removeQuestion(*ask, wt, removeWhere{place: u.state.PlaceName(wt.RemEnv), folder: place.FolderThere(cmp.Or(ask.Path, wt.Path)), inIt: u.removeInIt(wt), waiting: core.WaitingGoesSays(u.state.WaitingIn(wt), "the worktree")})
	spec.Closes = core.EndRemoveAsk{ID: ask.ID}
	u.OpenConfirm(spec)
	if ask.BranchSet {
		u.dialog.deleteBranch.Value = ask.DeleteBranch
	}
}

type removeWhere struct {
	place   string
	folder  string
	inIt    []string
	waiting string
}

func (u *UI) removeInIt(wt core.Worktree) []string {
	var out []string
	for _, t := range wt.Tabs {
		for _, p := range t.Panes {
			said := map[bool]string{true: string(p.Kind), false: string(p.Kind) + " “" + t.Title + "”"}[t.Title == ""]
			if ag, ok := u.state.AgentForPane(p.ID); ok {
				said = agentInIt(ag.Name, t.Title, ag.Status)
			}
			out = append(out, said)
		}
	}
	return out
}

func agentInIt(name, title string, status core.Status) string {
	does, on := "is idle", " in "
	switch status {
	case core.Blocked:
		does, on = "waits for your answer", " on "
	case core.Working:
		does, on = "works now", ", on "
	case core.Interrupted:
		does = "was cut off"
	}
	if title == "" {
		return name + " " + does
	}
	return name + " " + does + on + "“" + title + "”"
}

func waitingRow(says string) uiview.ConfirmRow {
	return uiview.ConfirmRow{Id: "waiting", Kind: "Waiting", Lines: []string{uiview.UpperFirst(says) + "."}, LineIds: []string{"waiting:says"}, Prose: true}
}

func removeQuestion(ask core.RemoveAsk, wt core.Worktree, at removeWhere) (spec uiview.ConfirmSpec) {
	defer func() { spec = withLastTry(ask, withLock(ask, spec)) }()
	name := wt.DisplayName()
	onPlace := name + " on " + at.place
	spec = uiview.ConfirmSpec{
		Title:      fmt.Sprintf("Remove %s and lose its work?", onPlace),
		Message:    "This can't be undone.",
		Action:     "Remove " + name,
		Cmd:        core.RemoveWorktree{ID: wt.ID, Force: true, KeepDefaults: true, Answered: ask.ID},
		Branch:     true,
		BranchName: wt.Branch,
	}
	if wt.Branch == "" || wt.Branch == "HEAD" {
		spec.BranchName = name
	}
	spec.Details = []uiview.ConfirmRow{{Id: "folder", Kind: "Folder", Lines: []string{at.folder}, LineIds: []string{"folder:path"}}}
	if len(at.inIt) > 0 {
		lines, ids := askLines("open", at.inIt, func(s string) string { return s })
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "in-it", Kind: "Closes", Lines: lines, LineIds: ids, Prose: true})
	}
	if at.waiting != "" {
		spec.Rows = append(spec.Rows, waitingRow(at.waiting))
	}
	onBranch := wt.Branch != "" && wt.Branch != "HEAD" && !ask.NoBranch
	if ask.Gone {
		spec.Title = fmt.Sprintf("Remove %s?", onPlace)
		spec.Message = fmt.Sprintf("%s's folder on %s is gone (%s). Remove unregisters it from git.", name, at.place, at.folder)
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
		spec.Message = placeOutcome(ask.NoUndo)
		if ask.NoUndo == "" {
			spec.Title = fmt.Sprintf("Remove %s?", onPlace)
			spec.BranchUnder = "Restore brings it back with the files."
			spec.Restores = ask.Hook == ""
		}
	} else {
		spec.Cmd = core.RemoveWorktree{ID: wt.ID, KeepDefaults: true}
	}
	kept := !work && ask.KeepRefRefused == "" && (len(ask.Commits) == 0 || onBranch || ask.KeepRef != "")
	if kept {
		spec.Title = fmt.Sprintf("Remove %s?", onPlace)
		spec.Message = "Its tabs close and its folder is deleted."
		switch {
		case ask.Hook != "":
			spec.Message += fmt.Sprintf(" The space's on-remove script runs first (%s), so this can't be undone.", ask.Hook)
		case ask.NoUndo == "":
			spec.Message = placeOutcome("")
			spec.Restores = true
		case strings.HasSuffix(ask.NoUndo, "can't be undone"):
			spec.Message += " " + ask.NoUndo + "."
		default:
			spec.Message += " It can't be set aside for Undo (" + ask.NoUndo + "), so this can't be undone."
		}
		spec.Plain = ask.Hook == ""
		if ask.Hook == "" && ask.NoUndo == "" {
			spec.Cmd = core.RemoveWorktree{ID: wt.ID, KeepDefaults: true, Undoable: true, Confirmed: true}
		}
	}
	setAside := work && ask.NoUndo == "" && ask.AsideRefused == ""
	waits := ask.NoUndo == "" && ask.AsideRefused == "" && (setAside || kept && ask.Hook == "")
	keeps := ask.NoUndo == "" && ask.AsideRefused == ""
	subs, files := submoduleLines(ask.Submodules, ask.Files)
	nested, files := nestedLines(files)
	if n := len(nested); n > 0 {
		what := "git doesn't look inside. It waits with the rest."
		if !keeps {
			what = "git doesn't look inside. It is deleted with the folder."
		}
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "nested", Kind: "Repositories of its own", Lost: !keeps, Lines: nested, LineIds: idsOf("nested", n), What: what})
	}
	if n := len(files); n > 0 {
		lines, ids := askLines("file", files, statusPath)
		row := uiview.ConfirmRow{Id: "files", Group: counted(n, "uncommitted file", "uncommitted files"), Lost: !setAside, Files: true, Lines: lines, LineIds: ids, LineEnds: statusWords(files)}
		spec.Rows = append(spec.Rows, row)
	}
	if ask.KeepRefRefused != "" {
		row := uiview.ConfirmRow{Id: "commits", Group: "Commits on no branch", Lost: true, What: "Not kept as a ref: " + strings.TrimSuffix(ask.KeepRefRefused, ".")}
		if len(ask.Commits) > 0 {
			row.Group, row.Commits = counted(len(ask.Commits), "commit", "commits")+" on no branch", true
			row.Lines, row.LineIds = askLines("commit", ask.Commits, func(s string) string { return s })
		} else {
			row.Name, row.Prose = "Its commits no ref holds", true
		}
		spec.Rows = append(spec.Rows, row)
	} else if n := len(ask.Commits); n > 0 {
		where := " on no branch"
		if ask.Base != "" {
			where = " not in " + ask.Base
		}
		lines, ids := askLines("commit", ask.Commits, func(s string) string { return s })
		row := uiview.ConfirmRow{Id: "commits", Group: counted(n, "commit", "commits") + where, Commits: true, Lost: !onBranch && ask.KeepRef == "", Lines: lines, LineIds: ids}
		switch stay := map[bool]string{true: "It stays", false: "They stay"}[n == 1]; {
		case onBranch:
			row.What = stay + " on " + wt.Branch + "."
		case ask.KeepRef != "":
			row.What = stay + " as " + ask.KeepRef + "."
		}
		spec.Rows = append(spec.Rows, row)
	}
	if n := len(subs); n > 0 {
		row := uiview.ConfirmRow{Id: "submodules", Kind: "Submodules", Lost: !waits, Lines: subs, LineIds: idsOf("submodule", n)}
		row.What = submoduleWaits
		if !keeps {
			row.What = at.place + " can't keep the folder (" + cmp.Or(ask.AsideRefused, ask.NoUndo) + "), and bento doesn't look inside a submodule: commits no remote has, a stash or changed files in one are deleted with it."
		}
		spec.Rows = append(spec.Rows, row)
	}
	if ask.Open != "" {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "operation", Kind: "In progress", Lost: !keeps, Lines: []string{core.OpenWords(ask.Open, ask.Stash, keeps)}, LineIds: idsOf("operation", 1), Prose: true})
	}
	if list := ignoredList(ask.Ignored, ask.Own, ask.IgnoredFiles); len(list) > 0 {
		words, _ := askIgnoredWords(ask)
		row := ignoredRow(list, words)
		row.Lost = !waits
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
	pos := 0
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

func nestedLines(files []string) (lines, rest []string) {
	for _, f := range files {
		p, ok := strings.CutPrefix(f, "?? ")
		if !ok || !strings.HasSuffix(p, "/") {
			rest = append(rest, f)
			continue
		}
		lines = append(lines, p)
	}
	return lines, rest
}

func submoduleLines(subs, files []string) (lines, rest []string) {
	seen := map[string]bool{}
	for _, sub := range subs {
		if seen[sub] {
			continue
		}
		seen[sub] = true
		lines = append(lines, sub+"/")
	}
	for _, f := range files {
		p := statusPath(f)
		if name, ok := strings.CutSuffix(p, " (a submodule no longer checked out)"); ok {
			lines = append(lines, name+" (no longer checked out)")
			continue
		}
		rest = append(rest, f)
	}
	return lines, rest
}

const submoduleWaits = "bento doesn't look inside a submodule. Unpushed commits, stashes, changed files and inner submodules in one wait with the rest."

func placeOutcome(noUndo string) string {
	switch {
	case noUndo == "":
		return "It waits 7 days in Removed Worktrees, where Restore brings it back."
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
	var out []string
	for _, l := range ignoredList(ignored, own, files) {
		out = append(out, l.String())
	}
	return out
}

type ignoredLine struct{ path, says string }

func (l ignoredLine) String() string {
	switch {
	case l.path == "":
		return l.says
	case l.says == "":
		return l.path
	}
	return l.path + " (" + l.says + ")"
}

var ignoredSays = []string{" (couldn't be read", " (2,000+ files)", " (a git repository of its own)"}

func ignoredSaid(p string) ignoredLine {
	if strings.HasPrefix(p, "files git ignores (") {
		return ignoredLine{says: p}
	}
	for _, s := range ignoredSays {
		if i := strings.Index(p, s); i > 0 {
			return ignoredLine{path: p[:i], says: strings.TrimSuffix(p[i+2:], ")")}
		}
	}
	return ignoredLine{path: p}
}

func ignoredRow(list []ignoredLine, count string) uiview.ConfirmRow {
	row := uiview.ConfirmRow{Id: "ignored"}
	for i, l := range list {
		id := fmt.Sprintf("ignored:%d", i)
		if l.path == "" {
			row.Lines, row.LineEnds = append(row.Lines, l.says), append(row.LineEnds, "")
			row.LineIds = append(row.LineIds, id+":more")
			continue
		}
		row.Files = true
		row.Lines, row.LineEnds = append(row.Lines, l.path), append(row.LineEnds, l.says)
		row.LineIds = append(row.LineIds, id)
	}
	if row.Files {
		row.Group = uiview.UpperFirst(cmp.Or(count, "files git ignores"))
		for i, l := range list {
			if l.path == "" {
				rest := strings.TrimSuffix(l.says, " git ignores")
				row.Lines[i] = map[bool]string{true: "and more", false: rest}[rest == "more files"]
			}
		}
		return row
	}
	row.Kind, row.Prose = "Ignored by git", true
	row.LineIds = idsOf("ignored", len(list))
	if count != "" && !slices.Contains(row.Lines, count) {
		row.What = uiview.UpperFirst(count) + "."
	}
	return row
}

func ignoredList(ignored, own []string, files int) []ignoredLine {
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
	var out []ignoredLine
	for i, p := range named {
		if i == ownNamed {
			out = append(out, ignoredLine{says: fmt.Sprintf("+%d more", len(named)-i)})
			break
		}
		out = append(out, ignoredLine{path: p})
	}
	for _, p := range said {
		l := ignoredSaid(p)
		out = append(out, l)
	}
	if rest > 0 {
		more := map[bool]string{true: "more ", false: ""}[len(out) > 0]
		line := more + "files git ignores"
		if files > 0 {
			line = fmt.Sprintf("%s %s", grouped(files), more+map[bool]string{true: "file git ignores", false: "files git ignores"}[files == 1])
		}
		out = append(out, ignoredLine{says: line})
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

func statusWords(files []string) []string {
	out := make([]string, len(files))
	for i, f := range files {
		xy := f[:min(2, len(f))]
		switch {
		case strings.ContainsAny(xy, "?A"):
			out[i] = "New"
		case strings.Contains(xy, "D"):
			out[i] = "Deleted"
		case strings.Contains(xy, "R"):
			out[i] = "Renamed"
		}
	}
	return out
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
