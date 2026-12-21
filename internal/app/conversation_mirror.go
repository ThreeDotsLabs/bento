package app

import (
	"context"
	"crypto/sha256"
	"log/slog"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	mirrorEvery = 2 * time.Minute
	mirrorAfter = 10 * time.Second
)

type conversationMirror struct {
	next    time.Time
	running bool
	sent    map[core.ID][32]byte
}

func (a *App) mirrorSoon(paneID core.ID) {
	if !a.opencodeBoxed(paneID) {
		return
	}
	if soon := a.now().Add(mirrorAfter); a.mirror.next.IsZero() || soon.Before(a.mirror.next) {
		a.mirror.next = soon
	}
}

func (a *App) tickConversationMirror(now time.Time) {
	if a.MirrorConversation == nil || a.mirror.running {
		return
	}
	if a.mirror.next.IsZero() {
		a.mirror.next = now.Add(mirrorEvery)
		return
	}
	if now.Before(a.mirror.next) {
		return
	}
	a.mirror.next = now.Add(mirrorEvery)
	type one struct {
		pane core.ID
		exp  agent.ConversationExporter
		dir  string
		sent [32]byte
	}
	var them []one
	for id, s := range a.sessions.each() {
		if s.exited || !a.opencodeBoxed(id) {
			continue
		}
		exp, ok := s.codex.(agent.ConversationExporter)
		if !ok {
			continue
		}
		dir, ok := a.mirrorDir(id)
		if !ok {
			continue
		}
		them = append(them, one{pane: id, exp: exp, dir: dir, sent: a.mirror.sent[id]})
	}
	for id := range a.mirror.sent {
		if _, ok := a.sessions.lookup(id); !ok {
			delete(a.mirror.sent, id)
		}
	}
	if len(them) == 0 {
		return
	}
	a.mirror.running = true
	mirror, l := a.MirrorConversation, a.opencodeMacLaunch()
	a.background(func() {
		got := map[core.ID][32]byte{}
		for _, o := range them {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			data, err := o.exp.ExportConversation(ctx)
			if err != nil {
				cancel()
				continue
			}
			sum := sha256.Sum256(data)
			if sum == o.sent {
				cancel()
				continue
			}
			if _, err := mirror(ctx, l, data, o.dir); err != nil {
				slog.Info("mirroring a conversation on this Mac", "pane", o.pane, "err", err)
			} else {
				got[o.pane] = sum
			}
			cancel()
		}
		a.post(func() {
			a.mirror.running = false
			if a.mirror.sent == nil {
				a.mirror.sent = map[core.ID][32]byte{}
			}
			for id, sum := range got {
				a.mirror.sent[id] = sum
			}
		})
	})
}

func (a *App) mirrorDir(paneID core.ID) (string, bool) {
	sp, wt, _, ok := a.State.Pane(paneID)
	if !ok {
		return "", false
	}
	if pl, ok := a.State.PlaceOfPane(paneID); ok && !pl.HoldsOpencodesOwnSignIn() {
		return sp.Path, sp.Path != ""
	}
	return wt.Path, wt.Path != ""
}
