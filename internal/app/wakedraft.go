package app

import (
	"context"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) handWakeDraft(now time.Time, s *session, ag core.Agent, idle bool) bool {
	d := ag.WakeDraft
	if d.Handing {
		return false
	}
	if d.Empty() || !idle || !ag.WakeDraftGoes() || !sessionDrew(s) || a.atPassword(ag.PaneID) {
		return true
	}
	if d.Moved && len(ag.Outbox) > 0 {
		return true
	}
	if d.Send {
		a.apply(now, core.WakeDraftDelivered{PaneID: ag.PaneID, Text: d.Text})
		a.apply(now, core.QueuePrompt{AgentID: ag.ID, Text: d.Text, Images: d.Images, At: now})
		return true
	}
	if s.run == nil {
		if t := s.terminal(); t != nil {
			_ = t.Paste(d.Text)
		}
		a.wakeDraftIn(now, ag, d.Text)
		return true
	}
	s.typing = true
	a.apply(now, core.WakeDraftHanding{PaneID: ag.PaneID, Text: d.Text, Handing: true})
	run := s.run
	a.background(func() {
		images := a.asTheAgentReads(s, d.Images)
		got, err := run.Prompt(context.Background(), agents.Prompt{Text: d.Text, Images: images, Unsent: true})
		a.post(func() {
			s.typing = false
			now := a.now()
			if a.sessions.get(ag.PaneID) != s {
				a.apply(now, core.WakeDraftHanding{PaneID: ag.PaneID, Text: d.Text})
				return
			}
			if err != nil {
				a.apply(now, core.WakeDraftHanding{PaneID: ag.PaneID, Text: d.Text})
				while := "woke"
				if d.Moved {
					while = "moved"
				}
				left := d
				if cur, ok := a.State.AgentForPane(ag.PaneID); ok && !cur.WakeDraft.Empty() {
					left = cur.WakeDraft
				}
				again := core.SetWakeDraft{PaneID: ag.PaneID, Text: left.Text, Images: left.Images, Send: left.Send}
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not type into " + agentName(ag),
					Body:    errThen(err, "What you typed while it "+while+" stays in its tab."),
					Actions: []core.NoticeAction{{Label: "Try Again", Cmd: again}}}})
				return
			}
			a.imagesUnsure(now, s, ag, got.MissedImages, images)
			var next core.WakeDraft
			if cur, ok := a.State.AgentForPane(ag.PaneID); ok {
				next = cur.WakeDraft
			}
			a.wakeDraftIn(now, ag, d.Text)
			a.wakeDraftNext(now, s, ag, d.Text, next)
			a.deliverOutbox(now, ag.ID)
		})
	})
	return false
}

func (a *App) wakeDraftNext(now time.Time, s *session, ag core.Agent, typed string, next core.WakeDraft) {
	rest, ok := strings.CutPrefix(next.Next, typed)
	if !ok {
		if next.Next != "" {
			a.apply(now, core.SetWakeDraft{PaneID: ag.PaneID, Text: next.Next, Images: next.Images, Send: next.NextSend})
		}
		return
	}
	t := s.terminal()
	if t == nil {
		return
	}
	if rest != "" {
		_ = t.Paste(rest)
	}
	if next.NextSend {
		_ = t.Write([]byte("\r"))
		a.apply(now, core.SetAgentUnsent{AgentID: ag.ID, Unsent: false})
	}
}

func (a *App) wakeDraftIn(now time.Time, ag core.Agent, text string) {
	a.apply(now, core.WakeDraftDelivered{PaneID: ag.PaneID, Text: text})
	a.apply(now, core.SetAgentUnsent{AgentID: ag.ID, Unsent: true})
}

func sessionDrew(s *session) bool {
	switch {
	case s.run != nil:
		return s.run.Shown()
	case s.term != nil:
		return s.term.Drew()
	}
	return true
}
