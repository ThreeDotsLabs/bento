package ui

import (
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type sheetAgain struct {
	kept    map[string]keptSheet
	waiting []waitingSheet
}

type keptSheet struct {
	f                 *taskField
	at                *windowview.NewTabPlace
	seen              bool
	startedAt, failed time.Time
	notice            core.ID
	comes             bool
}

type waitingSheet struct {
	key    string
	branch string
	draft  bool
	start  *core.NewWorktree
	foot   string
	atQuit *core.SheetAtQuit
}

func sheetAgainKey(space core.ID, branch string) string { return string(space) + "\x00" + branch }

func (u *UI) keepStartedSheet(f *taskField, branch string) {
	s := &u.sheetAgain
	if s.kept == nil {
		s.kept = map[string]keptSheet{}
	}
	k := keptSheet{f: f, startedAt: u.now}
	if at := u.popup.at; at != nil {
		place := *at
		k.at = &place
	}
	s.kept[sheetAgainKey(f.space, branch)] = k
}

func (u *UI) HoldForSheetAgain(cmd core.Command) bool {
	switch c := cmd.(type) {
	case core.CancelCreate:
		k := sheetAgainKey(c.SpaceID, c.Branch)
		if _, ok := u.sheetAgain.kept[k]; !ok || c.Reopened {
			return false
		}
		u.sheetAgain.waiting = append(u.sheetAgain.waiting, waitingSheet{key: k, branch: c.Branch})
		c.Reopened = true
		u.sink.Push(c)
		u.pollSheetAgain()
		return true
	case core.EditNewWorktree:
		w := waitingSheet{key: sheetAgainKey(c.SpaceID, c.Branch), branch: c.Branch, draft: true}
		if c.Request != nil {
			w.start = c.Request
		}
		u.sheetAgain.waiting = append(u.sheetAgain.waiting, w)
		u.pollSheetAgain()
		return true
	}
	return false
}

func (u *UI) pollSheetAgain() {
	u.sheetBackDue()
	s := &u.sheetAgain
	if len(s.kept) > 0 && len(s.waiting) == 0 {
		for key, k := range s.kept {
			switch shown := u.creationShown(key); {
			case shown && !k.seen:
				k.seen = true
				s.kept[key] = k
			case !shown && k.seen:
				delete(s.kept, key)
			}
		}
	}
	if len(s.waiting) == 0 || u.Modal() != "" {
		return
	}
	w := s.waiting[0]
	s.waiting = s.waiting[1:]
	if w.atQuit != nil {
		u.openSheetAtQuit(w.atQuit)
		return
	}
	if w.start != nil {
		delete(s.kept, w.key)
		u.openCancelledSheet(w)
		return
	}
	k, ok := s.kept[w.key]
	delete(s.kept, w.key)
	if !ok {
		space, _, _ := strings.Cut(w.key, "\x00")
		u.openNewWorktree(core.ID(space))
		if f := u.popup.task; f != nil && !f.given.on {
			f.branch.SetText(w.branch)
			f.edited = true
		}
		return
	}
	u.reopenSheet(k, w.draft)
}

func (u *UI) creationShown(key string) bool {
	for _, n := range u.state.Notices {
		if n.Kind == core.CreateKind && sheetAgainKey(n.SpaceID, n.Branch) == key {
			return true
		}
	}
	return false
}

func (u *UI) reopenSheet(k keptSheet, draft bool) {
	sp, ok := u.state.Space(k.f.space)
	if !ok || sp.NoGit || len(sp.Worktrees) == 0 {
		return
	}
	f := k.f
	f.started, f.focus, f.focusNow = false, taskFocusText, true
	f.taken, f.local = map[string]bool{}, map[string]bool{}
	for i := range sp.Worktrees {
		f.taken[sp.Worktrees[i].Branch] = true
	}
	if u.repos != nil && sp.Path != "" {
		for _, b := range u.repos.LocalBranches(uiview.ExpandHomeUI(u.Home(), sp.Path)) {
			f.taken[b], f.local[b] = true, true
		}
	}
	f.again, f.draft = !draft, ""
	if draft {
		f.draft = sp.TaskDraft
		f.text.SetText(sp.TaskDraft)
		f.images.reset(sp.TaskDraftImages)
	}
	f.given.on, f.given.came = true, time.Time{}
	f.text.SetCaret(f.text.Len(), f.text.Len())
	u.openPopup(popupState{PopupList: uiview.PopupList{Kind: uiview.PopupNewTab}})
	u.popup.at = k.at
	u.popup.task = f
}

func draftBeside(f *taskField, sp core.Space, text string, images []core.PromptImage) (string, []core.PromptImage) {
	cur := strings.TrimSpace(sp.TaskDraft)
	if cur == "" || cur == strings.TrimSpace(text) {
		return text, images
	}
	added := cur
	if !f.again {
		was := strings.TrimSpace(f.draft)
		if cur == was {
			return text, images
		}
		if was != "" {
			added = strings.TrimSpace(strings.TrimSuffix(cur, "\n\n"+was))
		}
	}
	if strings.TrimSpace(text) == "" {
		return added, core.ImagesIn(added, sp.TaskDraftImages)
	}
	return core.JoinPrompts(text, images, added, sp.TaskDraftImages)
}

func (u *UI) sheetWaitsWords() string {
	w := u.sheetAgain.waiting
	switch len(w) {
	case 0:
		return ""
	case 1:
		return w[0].branch + ", cancelled, opens here when you close or start this one."
	}
	return w[0].branch + " and " + plural(len(w)-1, "more", "more") + ", cancelled, open here one by one when you close or start this one."
}

func (u *UI) sheetWaitsLine(gtx layout.Context) layout.Dimensions {
	words := u.sheetWaitsWords()
	if words == "" {
		return layout.Dimensions{}
	}
	return layout.Inset{Top: asksheet.Gap / 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Caution, words)
		l.MaxLines = 2
		return kit.LabelledBox("task-sheet-waits", l.Layout)(gtx)
	})
}
