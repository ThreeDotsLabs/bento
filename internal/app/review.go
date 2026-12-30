package app

import (
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

func (a *App) outboxWaits(pane core.ID) bool {
	ag, ok := a.State.AgentForPane(pane)
	return ok && slices.ContainsFunc(ag.Outbox, core.OutboxItem.Movable)
}

func (a *App) deliverOutbox(now time.Time, agentID core.ID) {
	ag, ok := a.State.Agent(agentID)
	if !ok || !ag.Waits() {
		return
	}
	s := a.sessions.get(ag.PaneID)
	if s == nil || s.exited || s.ending {
		return
	}
	if a.atPassword(ag.PaneID) {
		return
	}
	if s.run == nil && s.codex == nil && !(s.remEnvCodex && a.typesOnRemEnv(ag.PaneID, "")) {
		a.handWakeDraft(now, s, ag, ag.Status == core.Idle || ag.Status == core.Done || ag.Status == core.Interrupted)
		return
	}
	if _, wt, p, ok := a.State.Pane(ag.PaneID); ok && wt.RemEnv != "" && p.RemEnvTerm == "" {
		return
	}
	if _, _, p, ok := a.State.Pane(ag.PaneID); ok && p.RemEnvLinkDown {
		return
	}
	if _, holds := a.State.ContinueHolds(ag.PaneID); holds {
		return
	}
	if s.codexSending || s.typing || s.remEnvTyping != "" {
		return
	}
	if s.codexFailed != "" {
		for _, item := range ag.Outbox {
			if item.ID == s.codexFailed {
				return
			}
		}
		s.codexFailed = ""
	}
	if a.deliverNotes(s, ag) {
		return
	}
	channel := a.hooks != nil && a.hooks.ChannelConnected(ag.PaneID)
	if ag.Held() && !channel {
		return
	}
	if !a.handWakeDraft(now, s, ag, atPrompt(ag)) {
		return
	}
	if s.codexSending || s.typing || s.remEnvTyping != "" {
		return
	}
	if ag, ok = a.State.Agent(agentID); !ok {
		return
	}
	var delivered []core.ID
	asks := false
	for _, item := range a.State.OutboxNext(&ag, channel) {
		if asks && !item.Forced {
			continue
		}
		if item.Ship && !ag.InTurn() && item.Typed.IsZero() {
			if len(delivered) > 0 {
				break
			}
			text, ready := a.shipAskText(now, ag, item)
			if !ready {
				asks = true
				continue
			}
			if text != item.Text {
				a.apply(now, core.RetextShipAsk{AgentID: ag.ID, ItemID: item.ID, Text: text})
				return
			}
		}
		src, ready := a.messageSource(ag.ID, item)
		if !ready {
			break
		}
		msg := a.State.RenderOutboxItemWith(item, src)
		if msg == "" {
			delivered = append(delivered, item.ID)
			continue
		}
		s.givesWords(item, msg)
		if len(item.Images) > 0 {
			if !a.deliverCodexOutbox(s, ag, item, msg) && !ag.Held() && s.run != nil {
				a.typeItem(s, ag, item, msg)
			}
			break
		}
		if channel {
			if a.hooks.SendChannel(ag.PaneID, agent.ChannelMessage{Content: msg, Meta: map[string]string{"source": "bento_review"}}) {
				delivered = append(delivered, item.ID)
				continue
			}
		}
		if a.deliverCodexOutbox(s, ag, item, msg) {
			break
		}
		if ag.Held() {
			break
		}
		if a.typesOnRemEnv(ag.PaneID, msg) {
			a.typeOnRemEnv(s, ag, item, msg)
			break
		}
		if s.run != nil {
			a.typeItem(s, ag, item, msg)
		}
		break
	}
	for _, item := range ag.Outbox {
		if e := a.outboxTexts[item.ID]; e != nil && !e.loading {
			delete(a.outboxTexts, item.ID)
		}
	}
	if len(delivered) > 0 {
		a.apply(now, core.OutboxDelivered{AgentID: ag.ID, ItemIDs: delivered})
	}
}

const bentosWordsKept = 8

func (s *session) givesWords(item core.OutboxItem, msg string) {
	msg = strings.TrimSpace(msg)
	if !item.BentosWords() || slices.Contains(s.bentosWords, msg) {
		return
	}
	s.bentosWords = append(s.bentosWords, msg)
	if over := len(s.bentosWords) - bentosWordsKept; over > 0 {
		s.bentosWords = slices.Delete(s.bentosWords, 0, over)
	}
}

func (s *session) tookBentosWords(prompt string) bool {
	if s == nil {
		return false
	}
	i := slices.IndexFunc(s.bentosWords, func(w string) bool { return core.SamePrompt(w, prompt) })
	if i < 0 {
		return false
	}
	s.bentosWords = slices.Delete(s.bentosWords, i, i+1)
	return true
}

type outboxText struct {
	loading bool
	texts   map[string][]string
}

const maxMessageFile = 4 << 20

func (a *App) messageSource(agentID core.ID, item core.OutboxItem) (core.MessageSource, bool) {
	src := core.MessageSource{}
	if pr, ok := a.PRForBranch(item.WorktreeID); ok {
		src.OwnPR = pr.Number
	}
	var paths []string
	for _, id := range item.ThreadIDs {
		_, t, ok := a.State.Thread(id)
		if ok && t.Side != core.SideOld && t.Shared(src.OwnPR) && len(t.Quote) > 0 && !slices.Contains(paths, t.Path) {
			paths = append(paths, t.Path)
		}
	}
	dir, ok := a.worktreeDir(item.WorktreeID)
	if len(paths) == 0 || !ok {
		return src, true
	}
	if e, ok := a.outboxTexts[item.ID]; ok {
		if e.loading {
			return src, false
		}
		src.Text = func(p string) ([]string, bool) {
			lines, ok := e.texts[p]
			return lines, ok
		}
		return src, true
	}
	if a.outboxTexts == nil {
		a.outboxTexts = map[core.ID]*outboxText{}
	}
	e := &outboxText{loading: true}
	a.outboxTexts[item.ID] = e
	a.background(func() {
		texts := map[string][]string{}
		for _, p := range paths {
			if b, ok := readMessageFile(a.Files, dir, p); ok {
				texts[p] = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
			}
		}
		a.post(func() {
			if a.outboxTexts[item.ID] != e {
				return
			}
			e.loading, e.texts = false, texts
			a.deliverOutbox(a.now(), agentID)
		})
	})
	return src, false
}

func readMessageFile(fsys files.FS, dir, p string) ([]byte, bool) {
	f, err := files.OpenUnder(fsys, dir, p)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || st.Size() > maxMessageFile {
		return nil, false
	}
	b, err := io.ReadAll(io.LimitReader(f, maxMessageFile+1))
	if err != nil || len(b) > maxMessageFile {
		return nil, false
	}
	return b, true
}

func agentName(ag core.Agent) string {
	if ag.Name != "" {
		return ag.Name
	}
	return "the agent"
}

func (a *App) announceThreadsDone(now time.Time, ev core.ThreadsDone) {
	ag, ok := a.State.Agent(ev.AgentID)
	if !ok {
		return
	}
	title := a.agentTitle(ag) + " finished"
	body := fmt.Sprintf("Your comment on %s", path.Base(ev.Paths[0]))
	if len(ev.ThreadIDs) > 1 {
		body = fmt.Sprintf("Your %d comments on %s", len(ev.ThreadIDs), strings.Join(basenames(ev.Paths), ", "))
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Title:     title,
		Body:      body,
		Info:      true,
		Open:      core.RevealThread{WorktreeID: ev.WorktreeID, ThreadID: ev.ThreadIDs[0]},
		OpenLabel: "Show comment",
	}})
	a.refreshIfLoaded(ev.WorktreeID)
}

func (a *App) agentTitle(ag core.Agent) string {
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				if t.ID == ag.TabID {
					return t.Title
				}
			}
		}
	}
	return agentName(ag)
}

func basenames(paths []string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = path.Base(p)
	}
	return out
}

func atPrompt(ag core.Agent) bool {
	return ag.Status == core.Idle || ag.Status == core.Done || ag.Status == core.Interrupted
}
