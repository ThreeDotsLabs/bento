package core

import (
	"slices"
	"strconv"
	"strings"
)

type RemEnvMainDiff struct {
	SpaceID, RemEnv ID
	Branch          string
	Theirs, Ours    int
	Copies          int
	Stuck           string
	Named           []CommitNamed
	There, Mac      string
}

type CommitNamed struct{ Short, Subject string }

func (d RemEnvMainDiff) OnlyAhead() bool { return d.Ours == 0 && !d.Rewritten() }

func (d RemEnvMainDiff) Rewritten() bool { return d.Theirs == 0 }

func KeptMainRef(branch, had string) string {
	return "refs/bento/replaced/" + branch + "/" + had
}

const BringMainLabel = "Bring Them to This Mac"

func UseMacMainLabel(branch string) string { return "Use This Mac's " + branch + " There" }

func commitsWord(n int) string {
	if n == 1 {
		return "1 commit"
	}
	return strconv.Itoa(n) + " commits"
}

func RemEnvMainTitle(d RemEnvMainDiff, place string) string {
	if d.Rewritten() {
		return d.Branch + " on " + place + " is still " + ThisMac + "'s " + d.Branch + " from before it was rewritten."
	}
	list := namedList(d)
	title := d.Branch + " on " + place + " has " + commitsWord(d.Theirs) + " " + ThisMac + "'s " + d.Branch + " lacks"
	if list != "" {
		title += " (" + list + ")"
	}
	return title + "."
}

func namedList(d RemEnvMainDiff) string {
	var named []string
	for _, c := range d.Named {
		named = append(named, strings.TrimSpace(c.Short+" "+c.Subject))
	}
	list := strings.Join(named, ", ")
	if more := d.Theirs - len(named); more > 0 && len(named) > 0 {
		list += " and " + strconv.Itoa(more) + " more"
	}
	return list
}

func BringMainMenuLabel(d RemEnvMainDiff) string {
	n := strconv.Itoa(d.Theirs) + " Commits"
	if d.Theirs == 1 {
		n = "Commit"
	}
	return "Bring " + d.Branch + "'s " + n + " to This Mac"
}

func BringMainMenuLine(d RemEnvMainDiff, place string) string {
	line := "from " + place
	if list := namedList(d); list != "" {
		line += ": " + list
	}
	them := "them"
	if d.Theirs == 1 {
		them = "it"
	}
	return line + " · " + ThisMac + "'s " + d.Branch + " moves forward to " + them
}

func UseMacMainMenuLabel(d RemEnvMainDiff, place string, mainsRow bool) string {
	if mainsRow {
		return UseMacMainLabel(d.Branch)
	}
	return "Use This Mac's " + d.Branch + " on " + place
}

func RemEnvMainBody(d RemEnvMainDiff, place string) string {
	if d.Rewritten() {
		body := "Its commits are the same changes as " + ThisMac + "'s, under other ids, so it has nothing of its own."
		if d.Stuck != "" {
			body = "bento couldn't move it: " + strings.TrimSuffix(d.Stuck, ".") + ". " + body
		}
		return body + " " + UseMacMainLabel(d.Branch) + " " + useMacMainDoes(d, place) + "."
	}
	if d.OnlyAhead() {
		them := "them"
		if d.Theirs == 1 {
			them = "it"
		}
		return ThisMac + "'s " + d.Branch + " has no commit " + d.Branch + " on " + place + " lacks, so " + BringMainLabel + " moves it forward to " + them + ", with no merge."
	}
	return ThisMac + "'s " + d.Branch + " has " + commitsWord(d.Ours) + " " + d.Branch + " on " + place + " lacks, so neither can just move forward to the other. " +
		UseMacMainLabel(d.Branch) + " " + useMacMainDoes(d, place) + "."
}

func useMacMainDoes(d RemEnvMainDiff, place string) string {
	return "makes " + d.Branch + " on " + place + " the same as " + ThisMac + "'s; " + UseMacMainKeeps(d, place)
}

func UseMacMainKeeps(d RemEnvMainDiff, place string) string {
	n := d.Theirs
	if d.Rewritten() {
		n = d.Copies
	}
	its := "its " + commitsWord(n) + " are kept"
	if n == 1 {
		its = "its commit is kept"
	}
	return its + " on " + place + ", off " + d.Branch
}

func UseMacMainLine(d RemEnvMainDiff, place string) string {
	if !d.OnlyAhead() {
		return ""
	}
	return useMacMainDoes(d, place)
}

func RemEnvMainNote(d RemEnvMainDiff, place string, mainsRow bool) string {
	if d.Rewritten() {
		if mainsRow {
			return place + " · still " + ThisMac + "'s " + d.Branch + " from before it was rewritten"
		}
		return d.Branch + " on " + place + " is still " + ThisMac + "'s from before it was rewritten"
	}
	has := "has " + commitsWord(d.Theirs) + " " + ThisMac + "'s " + d.Branch + " lacks"
	if !d.OnlyAhead() {
		has += ", and lacks " + strconv.Itoa(d.Ours) + " of " + ThisMac + "'s"
	}
	if mainsRow {
		return place + " · " + has
	}
	return d.Branch + " on " + place + " " + has
}

func RemEnvMainBringRefused(branch, place string) string {
	return branch + " on " + place + " can't be brought to " + ThisMac + ": it and " + ThisMac + "'s " + branch + " each have commits the other lacks. " + UseMacMainLabel(branch) + " is the way on."
}

func RemEnvMainActions(d RemEnvMainDiff, place string, wt ID) []NoticeAction {
	use := NoticeAction{Label: UseMacMainLabel(d.Branch), Cmd: UseMacMainThere{WorktreeID: wt}, Plain: true, Beside: true, Line: UseMacMainLine(d, place)}
	if !d.OnlyAhead() {
		return []NoticeAction{use}
	}
	return []NoticeAction{{Label: BringMainLabel, Cmd: BringRemEnvMain{WorktreeID: wt}}, use}
}

func (s *State) RemEnvMainDiffOf(space, remEnv ID) (RemEnvMainDiff, bool) {
	for _, d := range s.RemEnvMains {
		if d.SpaceID == space && d.RemEnv == remEnv {
			return d, true
		}
	}
	return RemEnvMainDiff{}, false
}

func (s *State) RemEnvMainRow(wtID ID) (d RemEnvMainDiff, mainsRow, ok bool) {
	sp, wt := s.worktree(wtID)
	if wt == nil {
		return RemEnvMainDiff{}, false, false
	}
	d, ok = s.RemEnvMainDiffOf(sp.ID, wt.RemEnv)
	if !ok {
		return RemEnvMainDiff{}, false, false
	}
	if wt.Branch == d.Branch {
		return d, true, true
	}
	for i := range sp.Worktrees {
		w := &sp.Worktrees[i]
		if w.RemEnv == wt.RemEnv && w.Branch == d.Branch && !w.Gone {
			return RemEnvMainDiff{}, false, false
		}
	}
	return d, false, true
}

type RemEnvMainSaid struct {
	RemEnv ID     `json:"remEnv"`
	Repo   string `json:"repo"`
	There  string `json:"there"`
	Mac    string `json:"mac"`
}

func (s *State) RemEnvMainSaidOf(said RemEnvMainSaid) bool {
	return slices.Contains(s.RemEnvMainSaid, said)
}

type NoteRemEnvMainSaid struct{ Said RemEnvMainSaid }

func (NoteRemEnvMainSaid) isCommand() {}

type SetRemEnvMainDiff struct{ Diff RemEnvMainDiff }

type ClearRemEnvMainDiff struct{ SpaceID, RemEnv ID }

type BringRemEnvMain struct{ WorktreeID ID }

func (SetRemEnvMainDiff) isCommand()   {}
func (ClearRemEnvMainDiff) isCommand() {}
func (BringRemEnvMain) isCommand()     {}

type BringRemEnvMainRequested struct{ WorktreeID ID }

func (BringRemEnvMainRequested) isEvent() {}

type RemEnvMainsChanged struct{}

func (RemEnvMainsChanged) isEvent() {}

func (a *applier) applyRemEnvMain(cmd Command) error {
	switch c := cmd.(type) {
	case SetRemEnvMainDiff:
		d := c.Diff
		i := slices.IndexFunc(a.s.RemEnvMains, func(o RemEnvMainDiff) bool { return o.SpaceID == d.SpaceID && o.RemEnv == d.RemEnv })
		if i >= 0 {
			if remEnvMainSame(a.s.RemEnvMains[i], d) {
				return nil
			}
			a.s.RemEnvMains[i] = d
		} else {
			a.s.RemEnvMains = append(a.s.RemEnvMains, d)
		}
		a.emit(RemEnvMainsChanged{})
		return nil
	case ClearRemEnvMainDiff:
		before := len(a.s.RemEnvMains)
		a.s.RemEnvMains = slices.DeleteFunc(a.s.RemEnvMains, func(o RemEnvMainDiff) bool { return o.SpaceID == c.SpaceID && o.RemEnv == c.RemEnv })
		if len(a.s.RemEnvMains) != before {
			a.emit(RemEnvMainsChanged{})
		}
		return nil
	case NoteRemEnvMainSaid:
		d := c.Said
		a.s.RemEnvMainSaid = slices.DeleteFunc(a.s.RemEnvMainSaid, func(o RemEnvMainSaid) bool { return o.RemEnv == d.RemEnv && o.Repo == d.Repo })
		a.s.RemEnvMainSaid = append(a.s.RemEnvMainSaid, d)
		return nil
	case BringRemEnvMain:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		a.emit(BringRemEnvMainRequested{WorktreeID: c.WorktreeID})
		return nil
	}
	return ErrUnknownCommand
}

func remEnvMainSame(a, b RemEnvMainDiff) bool {
	return a.Branch == b.Branch && a.Theirs == b.Theirs && a.Ours == b.Ours && a.Copies == b.Copies && a.Stuck == b.Stuck && a.There == b.There && a.Mac == b.Mac && slices.Equal(a.Named, b.Named)
}
