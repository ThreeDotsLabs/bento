package app

import (
	"context"
	"errors"
	"strconv"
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
	a.apply(a.now(), core.OutboxDelivering{AgentID: ag.ID, ItemID: item.ID})
	early := earlyWords(ag, msg)
	id := string(item.ID)
	if item.Sends > 0 {
		id += "-" + strconv.Itoa(item.Sends)
	}
	term := p.RemEnvTerm
	parts := [][]byte{[]byte(paste.Bracketed(msg)), []byte("\r")}
	a.background(func() {
		err := func() error {
			api, release, err := a.remEnvAPIAsked(h)
			if err != nil {
				return err
			}
			defer release()
			ctx, cancel := context.WithTimeout(context.Background(), remEnvTypeWait)
			defer cancel()
			_, err = api.TypeItem(ctx, term, id, parts)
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
				if item.Forced {
					a.apply(now, core.OutboxNotSent{AgentID: ag.ID})
					a.apply(now, core.AddNotice{Notice: sendFailedNotice("Could not send to "+agentName(ag), ag, err, sendFailedThen(item))})
				}
			default:
				a.apply(now, core.OutboxDelivered{AgentID: ag.ID, ItemIDs: []core.ID{item.ID}, Early: early})
				a.Notify.Hurry(now, ag.ID)
			}
		})
	})
}
