package app

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) imagesInside(s *session, images []core.PromptImage) func(core.PromptImage) string {
	paths := map[int]string{}
	for _, im := range images {
		paths[im.N] = im.Path
		if s.pasteMac == "" {
			continue
		}
		b, err := a.Files.ReadFile(im.Path)
		if err != nil {
			continue
		}
		name := filepath.Base(im.Path)
		if err := writeAtomic(a.Files, filepath.Join(s.pasteMac, name), b, 0o644); err != nil {
			continue
		}
		paths[im.N] = filepath.Join(s.pasteInside, name)
	}
	return func(im core.PromptImage) string { return paths[im.N] }
}

func (a *App) asTheAgentReads(s *session, images []core.PromptImage) []core.PromptImage {
	inside := a.imagesInside(s, images)
	out := make([]core.PromptImage, len(images))
	for i, im := range images {
		out[i] = im
		out[i].Path = inside(im)
	}
	return out
}

func (a *App) typeItem(s *session, ag core.Agent, item core.OutboxItem, text string) {
	s.typing = true
	early := earlyWords(ag, text)
	wait := a.awaitPromptHook(s, ag, text, atPrompt(ag))
	run := s.run
	a.apply(a.now(), core.OutboxWriting{AgentID: ag.ID, ItemID: item.ID})
	a.background(func() {
		images := a.asTheAgentReads(s, item.Images)
		got, err := run.Prompt(context.Background(), agents.Prompt{Text: text, Images: images})
		typed := a.now()
		settle := func() {
			s.typing = false
			if a.sessions.get(ag.PaneID) != s {
				return
			}
			now := a.now()
			if err != nil {
				a.promptNotTyped(s, wait)
				unwritten := item.ID
				if len(item.Images) > 0 {
					unwritten = ""
				}
				a.apply(now, core.OutboxNotSent{AgentID: ag.ID, Unwritten: unwritten})
				if len(item.Images) > 0 {
					s.codexFailed = item.ID
				}
				a.apply(now, core.AddNotice{Notice: sendFailedNotice("Could not send to "+agentName(ag), ag, err, sendFailedThen(item))})
				return
			}
			a.imagesUnsure(now, s, ag, got.MissedImages, images)
			a.promptTyped(s, wait, typed)
			a.Notify.Hurry(now, ag.ID)
			a.apply(now, core.OutboxDelivered{AgentID: ag.ID, ItemIDs: []core.ID{item.ID}, Early: early})
			a.deliverOutbox(now, ag.ID)
		}
		s.typedResult.Store(&settle)
		a.post(func() { a.settleTyped(s) })
	})
}

func earlyWords(ag core.Agent, text string) string {
	if ag.Ready || strings.HasPrefix(strings.TrimSpace(text), "/") {
		return ""
	}
	return strings.TrimSpace(text)
}

func (a *App) settleTyped(s *session) {
	if f := s.typedResult.Swap(nil); f != nil {
		(*f)()
	}
}

func sendFailedThen(item core.OutboxItem) string {
	if len(item.Images) > 0 {
		return "The message remains in the outbox; check the tab before sending it again."
	}
	return "The message remains in the outbox."
}

func imagesNamed(ns []int) string {
	names := make([]string, len(ns))
	for i, n := range ns {
		names[i] = core.ImageToken(n)
	}
	if len(names) == 1 {
		return names[0]
	}
	return fmt.Sprintf("%s and %s", strings.Join(names[:len(names)-1], ", "), names[len(names)-1])
}

const imageCheckWait = 30 * time.Second

type unsureImages struct {
	agentID core.ID
	paths   map[int]string
	until   time.Time
}

func (a *App) imagesUnsure(now time.Time, s *session, ag core.Agent, missed []int, images []core.PromptImage) {
	if len(missed) == 0 {
		return
	}
	u := &unsureImages{agentID: ag.ID, paths: map[int]string{}, until: now.Add(imageCheckWait)}
	for _, n := range missed {
		for _, im := range images {
			if im.N == n {
				u.paths[n] = im.Path
			}
		}
	}
	s.imagesUnsure = u
}

func (a *App) checkImagesTaken(now time.Time, ev agent.Event) {
	s := a.sessions.get(ev.PaneID)
	if s == nil || s.imagesUnsure == nil || ev.Hook != agent.HookUserPromptSubmit || ev.AgentID != "" {
		return
	}
	u := s.imagesUnsure
	s.imagesUnsure = nil
	var missed []int
	for n, path := range u.paths {
		if strings.Contains(ev.Prompt, path) {
			missed = append(missed, n)
		}
	}
	sort.Ints(missed)
	a.noticeImagesMissed(now, u.agentID, missed, "Its path went in as words, with the rest of the task. Paste the image into the tab again.")
}

func (a *App) tickImagesUnsure(now time.Time) {
	for _, s := range a.sessions.each() {
		u := s.imagesUnsure
		if u == nil || now.Before(u.until) {
			continue
		}
		s.imagesUnsure = nil
		missed := make([]int, 0, len(u.paths))
		for n := range u.paths {
			missed = append(missed, n)
		}
		sort.Ints(missed)
		a.noticeImagesMissed(now, u.agentID, missed, "No image showed in its tab while the task was typed. If it isn't there, paste it into the tab again.")
	}
}

func (a *App) noticeImagesMissed(now time.Time, agentID core.ID, missed []int, body string) {
	ag, ok := a.State.Agent(agentID)
	if len(missed) == 0 || !ok {
		return
	}
	sp, wt := a.whereIs(ag)
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Title:      agentName(ag) + " in " + sp.Name + " / " + wt.DisplayName() + " didn't take " + imagesNamed(missed),
		Body:       body,
		WorktreeID: wt.ID,
		Actions:    []core.NoticeAction{{Label: "Show Tab", Cmd: core.FocusAgent{ID: ag.ID}}},
	}})
}
