package app

import (
	"cmp"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

var errServerStays = errors.New("not removed: the server stays")

type serverRemovalWait struct {
	row   cardRow
	ended func(error)
}

type cardRow struct{ card, item core.ID }

func (a *App) runningRowOf(it core.ApprovalItem) cardRow {
	for _, c := range a.State.Approvals {
		if got, ok := c.Item(it.ID); ok && got.Kind == it.Kind && got.Result == core.ResultRunning {
			return cardRow{card: c.ID, item: it.ID}
		}
	}
	return cardRow{}
}

func (a *App) onServerRemovalEnded(id core.ID, row cardRow, ended func(error)) {
	st := a.remEnvsState()
	if st.serverRemovalWaits == nil {
		st.serverRemovalWaits = map[core.ID][]serverRemovalWait{}
	}
	st.serverRemovalWaits[id] = append(st.serverRemovalWaits[id], serverRemovalWait{row: row, ended: ended})
}

func (a *App) serverRemovalEnded(id core.ID, err error) {
	st := a.remEnvsState()
	waits := st.serverRemovalWaits[id]
	delete(st.serverRemovalWaits, id)
	delete(st.serverPast, id)
	delete(st.serverCancelled, id)
	for _, w := range waits {
		delete(a.rowStops, w.row.item)
		w.ended(err)
	}
}

var errServerRemovalCancelled = errors.New("cancelled before any agent there ended: nothing changed")

func (a *App) cancelServerRemoval(id core.ID) {
	st := a.remEnvsState()
	if st.serverPast[id] != "" {
		return
	}
	if q, asked := st.serverAsks[id]; asked {
		a.AnswerRemEnvServerAsk(q.ID, false)
		return
	}
	r := st.chores[id]
	if r == nil || r.op != "remove-server" {
		return
	}
	if st.serverCancelled == nil {
		st.serverCancelled = map[core.ID]bool{}
	}
	st.serverCancelled[id] = true
	r.stop()
}

func (a *App) serverRemovalPast(id core.ID, why string) {
	st := a.remEnvsState()
	if st.serverPast == nil {
		st.serverPast = map[core.ID]string{}
	}
	st.serverPast[id] = why
	a.serverRemovalCancel(id)
}

func (a *App) serverRemovalCancel(id core.ID) {
	why := a.remEnvsState().serverPast[id]
	for _, w := range a.remEnvsState().serverRemovalWaits[id] {
		card, ok := a.State.Card(w.row.card)
		if !ok {
			continue
		}
		it, ok := card.Item(w.row.item)
		if !ok || it.Result != core.ResultRunning {
			continue
		}
		var p core.RowProgress
		if it.Progress != nil {
			p = *it.Progress
		}
		p.Started = cmp.Or(p.Started, it.Began)
		p.Doing = cmp.Or(p.Doing, it.Title)
		p.Cancel, p.NoCancel = core.CancelRow{CardID: card.ID, ItemID: it.ID}, ""
		if why != "" {
			p.Cancel, p.NoCancel = nil, why
		}
		a.apply(a.now(), core.SetRowProgress{CardID: card.ID, ItemID: it.ID, Progress: p})
	}
}

func (a *App) serverAskWaits(q core.ServerRemoveAsk) {
	them := map[bool]string{true: "it", false: "them"}[q.Sessions() == 1]
	what := "bento asks the user whether to remove its server from " + q.Place + " with " + plural(q.Sessions(), "conversation", "conversations") +
		" only there: it couldn't copy " + them + " to This Mac, and the removal deletes " + them
	if q.Older != 0 {
		what = "bento asks the user whether to remove bento's server from " + q.Place + " without updating it"
	}
	for _, w := range a.remEnvsState().serverRemovalWaits[q.RemEnv] {
		if w.row.card != "" {
			a.rowWait(w.row.card, w.row.item, core.StepWait{What: what, Who: "the user", Since: a.now()}, false)
		}
	}
}

func (a *App) serverRemovalGoes(id core.ID) bool {
	_, asked := a.remEnvsState().serverAsks[id]
	return asked || a.remEnvLive(id).Doing != ""
}

func (a *App) askServerRemoval(h core.RemEnv, left notCopied, ended int, before bool) {
	st := a.remEnvsState()
	if st.serverAsks == nil {
		st.serverAsks = map[core.ID]core.ServerRemoveAsk{}
	}
	st.serverAskSeq++
	st.serverAsks[h.ID] = core.ServerRemoveAsk{
		ID:     core.ID(fmt.Sprintf("server-ask-%d", st.serverAskSeq)),
		RemEnv: h.ID, Place: h.Name,
		Folder:        path.Join(h.Facts.Home, remenv.AgentsRoot),
		Why:           left.why,
		Conversations: a.namedConversations(h, left.files),
		Ended:         ended, Before: before,
	}
	q := st.serverAsks[h.ID]
	_ = a.Dispatch(a.now(), core.SetRemEnvServerRemoval{ID: h.ID, At: a.now(), Asked: max(q.Sessions(), 1), Ended: ended})
	a.serverAskWaits(q)
	a.RefreshRemEnvConversations(h.ID)
}

func (a *App) sayServerAsksCut() {
	for _, h := range a.State.Settings.RemEnvs {
		r := h.ServerRemoval
		if r == nil || r.Asked == 0 || r.Said {
			continue
		}
		a.apply(a.now(), core.AddNotice{Notice: core.ServerAskCutNotice(h.ID, h.Name, *r)})
	}
}

func (a *App) RemEnvCopiesGoTo(id core.ID) string {
	var parts []string
	if home, err := a.macClaudeHome(); err == nil && home != "" {
		parts = append(parts, "Claude Code's to "+tildePath(a.Files, filepath.Join(home, "projects")))
	}
	if a.RemEnvConversationsDir != "" {
		parts = append(parts, "Codex's and OpenCode's to "+tildePath(a.Files, filepath.Join(a.RemEnvConversationsDir, string(id))))
	}
	return strings.Join(parts, ", ")
}

func (a *App) namedConversations(h core.RemEnv, files []core.NotCopiedFile) []core.NotCopiedFile {
	root := path.Join(h.Facts.Home, remenv.AgentsRoot) + "/"
	out := slices.Clone(files)
	for i := range out {
		f := &out[i]
		if rest, ok := strings.CutPrefix(f.Path, root); ok {
			f.Volume, _, _ = strings.Cut(rest, "/")
		}
		for _, sp := range a.State.Spaces {
			for _, wt := range sp.Worktrees {
				if wt.RemEnv != h.ID || f.Volume == "" || wt.AgentFolder() != f.Volume {
					continue
				}
				f.Worktree = cmp.Or(wt.Name, wt.Branch)
				for _, ag := range a.State.Agents {
					if ag.WorktreeID == wt.ID {
						f.Agent = a.State.AgentTitle(ag.ID)
						break
					}
				}
			}
		}
	}
	return out
}

func (a *App) askRemoveServerAnyway(id core.ID) {
	st := a.remEnvsState()
	why, ok := st.removeAnyway[id]
	h, known := a.State.RemEnv(id)
	if !ok || !known {
		return
	}
	if _, asked := st.serverAsks[id]; asked || a.remEnvLive(id).Doing != "" {
		return
	}
	if st.serverAsks == nil {
		st.serverAsks = map[core.ID]core.ServerRemoveAsk{}
	}
	st.serverAskSeq++
	st.serverAsks[id] = core.ServerRemoveAsk{
		ID:     core.ID(fmt.Sprintf("server-ask-%d", st.serverAskSeq)),
		RemEnv: id, Place: h.Name,
		Folder: path.Join(h.Facts.Home, remenv.AgentsRoot),
		Why:    why.why,
		Older:  why.older,
	}
	a.serverAskWaits(st.serverAsks[id])
}

func (a *App) RemEnvServerAsk() (core.ServerRemoveAsk, bool) {
	for _, h := range a.State.Settings.RemEnvs {
		if q, ok := a.remEnvsState().serverAsks[h.ID]; ok {
			return q, true
		}
	}
	return core.ServerRemoveAsk{}, false
}

func (a *App) RemEnvServerAskOn(id core.ID) (core.ServerRemoveAsk, bool) {
	q, ok := a.remEnvsState().serverAsks[id]
	return q, ok
}

func (a *App) AnswerRemEnvServerAsk(askID core.ID, remove bool) {
	st := a.remEnvsState()
	var q core.ServerRemoveAsk
	found := false
	for id, asked := range st.serverAsks {
		if asked.ID == askID {
			q, found = asked, true
			delete(st.serverAsks, id)
		}
	}
	if !found {
		return
	}
	a.forgetAskedPrompts(q.RemEnv)
	again := a.agentsAgainOn(q.RemEnv)
	delete(st.serverAskAgain, q.RemEnv)
	h, ok := a.State.RemEnv(q.RemEnv)
	if !ok {
		return
	}
	outcome := "cancelled"
	if remove {
		outcome = "removed"
	}
	if q.Older != 0 {
		outcome = map[bool]string{true: "remove anyway", false: "cancelled"}[remove]
		delete(st.removeAnyway, q.RemEnv)
	}
	a.logRemoval(RemoveLogEntry{
		Kind: "server", Worktree: h.Name, Tool: "bento's server", Who: "you",
		Place: h.Name, Path: q.Folder, Outcome: outcome, Shown: serverAskShown(q),
	})
	if !remove {
		delete(st.serverAccepted, h.ID)
		_ = a.Dispatch(a.now(), core.SetRemEnvServerRemoval{ID: h.ID, End: true})
		l := a.remEnvLive(h.ID)
		a.serverRemovalEnded(h.ID, errServerStays)
		if q.Older != 0 {
			l.Said = "bento's server on " + h.Name + " stays there, not updated"
			return
		}
		l.Said = leftWords(h.Name, q.Sessions(), q.Why) + ", so bento's server stays there with them"
		return
	}
	_ = a.Dispatch(a.now(), core.SetRemEnvServerRemoval{ID: h.ID, Answered: true})
	if doing := a.remEnvLive(h.ID).Doing; doing != "" || a.RemEnvs.Link == nil {
		if q.Before {
			_ = a.Dispatch(a.now(), core.SetRemEnvServerRemoval{ID: h.ID, End: true})
		}
		a.serverRemovalEnded(h.ID, errors.New("bento's server on "+h.Name+" wasn't removed: "+cmp.Or(doing, "this bento reaches no remote environment")))
		return
	}
	if q.Older != 0 {
		a.removeRemEnvServer(h.ID, false)
		return
	}
	if q.Before || again > 0 {
		if st.serverAccepted == nil {
			st.serverAccepted = map[core.ID]map[string]bool{}
		}
		if st.serverAccepted[h.ID] == nil {
			st.serverAccepted[h.ID] = map[string]bool{}
		}
		for _, c := range q.Conversations {
			st.serverAccepted[h.ID][c.Path] = true
		}
		a.removeRemEnvServer(h.ID, false)
		return
	}
	a.uninstallRemEnvServer(h)
}

func serverAskShown(q core.ServerRemoveAsk) string {
	if q.Older != 0 {
		return fmt.Sprintf("revision %d not updated (%s): the conversations of agents this Mac has no record of go with it", q.Older, q.Why)
	}
	parts := []string{fmt.Sprintf("%d not copied (%s)", len(q.Conversations), q.Why)}
	for _, c := range q.Conversations {
		parts = append(parts, fmt.Sprintf("%s %d", c.Path, c.Size))
	}
	return strings.Join(parts, "; ")
}
