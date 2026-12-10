package machelper

import (
	"context"

	"github.com/ThreeDotsLabs/bento/internal/helper"
)

type rereading struct {
	done chan struct{}
	k    helper.KeptKey
	ok   bool
}

func (r *relay) readAgain(ctx context.Context, k helper.KeptKey) (helper.KeptKey, bool) {
	if r.readKey == nil || len(k.Source) == 0 || k.Account != "" || r.isAttached() {
		return helper.KeptKey{}, false
	}
	id := k.Term + "\x00" + k.Kind
	r.mu.Lock()
	if c, ok := r.rereads[id]; ok {
		r.mu.Unlock()
		select {
		case <-c.done:
			return c.k, c.ok
		case <-ctx.Done():
			return helper.KeptKey{}, false
		}
	}
	c := &rereading{done: make(chan struct{})}
	if r.rereads == nil {
		r.rereads = map[string]*rereading{}
	}
	r.rereads[id] = c
	r.mu.Unlock()
	defer close(c.done)

	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), keyRefusedWait)
	got, err := r.readKey(rctx, k.Source)
	cancel()

	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.rereads, id)
	if err != nil || got.Key == "" {
		if r.log != nil {
			if err == nil {
				r.log("an agent's key was read again with bento closed and came empty: its requests wait for bento")
			} else {
				r.log("an agent's key couldn't be read again with bento closed: %v; its requests wait for bento", err)
			}
		}
		return helper.KeptKey{}, false
	}
	keys := r.keys[k.Term]
	for i := range keys {
		if keys[i].Kind != k.Kind || keys[i].Account != "" {
			continue
		}
		keys[i].Key, keys[i].ExpiresAt = got.Key, got.ExpiresAt
		if got.AccountID != "" {
			keys[i].AccountID = got.AccountID
		}
		c.k, c.ok = keys[i], true
	}
	if !c.ok {
		return helper.KeptKey{}, false
	}
	if r.keysChange != nil {
		close(r.keysChange)
		r.keysChange = nil
	}
	if r.log != nil {
		r.log("an agent's key was read again with bento closed")
	}
	return c.k, true
}
