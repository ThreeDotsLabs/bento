package app

import (
	"context"
	"errors"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/paste"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const remEnvTypeWait = 30 * time.Second

func (a *App) typesOnRemEnv(pane core.ID, msg string) bool {
	_, wt, p, ok := a.State.Pane(pane)
	if !ok || wt.RemEnv == "" || p.RemEnvTerm == "" || a.remEnvsState().noType[wt.RemEnv] {
		return false
	}
	return len(paste.Bracketed(msg))+1 <= remenv.MaxTypedItem
}

func (a *App) typeOnRemEnv(s *session, ag core.Agent, item core.OutboxItem, msg string) {
	_, wt, p, _ := a.State.Pane(ag.PaneID)
	h, ok := a.State.RemEnv(wt.RemEnv)
	if !ok || !remenv.ValidItemID(string(item.ID)) {
		return
	}
	s.remEnvTyping = item.ID
	term := p.RemEnvTerm
	parts := [][]byte{[]byte(paste.Bracketed(msg)), []byte("\r")}
	a.background(func() {
		err := func() error {
			api, release, err := a.remEnvAPI(h)
			if err != nil {
				return err
			}
			defer release()
			ctx, cancel := context.WithTimeout(context.Background(), remEnvTypeWait)
			defer cancel()
			_, err = api.TypeItem(ctx, term, string(item.ID), parts)
			return err
		}()
		a.post(func() {
			s.remEnvTyping = ""
			if a.sessions.get(ag.PaneID) != s {
				return
			}
			now := a.now()
			switch {
			case errors.Is(err, remenv.ErrNoType):
				a.remEnvsState().noType[h.ID] = true
				a.deliverOutbox(now, ag.ID)
			case err != nil:
			default:
				a.apply(now, core.OutboxDelivered{AgentID: ag.ID, ItemIDs: []core.ID{item.ID}})
				a.Notify.Hurry(now, ag.ID)
			}
		})
	})
}
