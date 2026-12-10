package machelper

import (
	"context"
	"net/http"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const keyRefusedWait = 30 * time.Second

func (r *relay) keyRefused(k helper.KeptKey) {
	r.mu.Lock()
	if r.refusedKeys == nil {
		r.refusedKeys = map[string]string{}
	}
	r.refusedKeys[k.Term] = k.Kind
	wake := r.refusedWake
	r.mu.Unlock()
	if wake != nil {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
	if r.log != nil {
		r.log("an agent's key was refused: the helper asks bento to read it again")
	}
}

func (r *relay) takeRefused() map[string]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.refusedKeys
	r.refusedKeys = nil
	return out
}

func (r *relay) sendRefused(write func(*remenvv1.ServerFrame) error, done <-chan struct{}) {
	wake := make(chan struct{}, 1)
	r.mu.Lock()
	r.refusedWake = wake
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		if r.refusedWake == wake {
			r.refusedWake = nil
		}
		r.mu.Unlock()
	}()
	for {
		for term, kind := range r.takeRefused() {
			if err := write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_KeyRefused{KeyRefused: &remenvv1.KeyRefused{TerminalId: term, Kind: kind}}}); err != nil {
				r.mu.Lock()
				if r.refusedKeys == nil {
					r.refusedKeys = map[string]string{}
				}
				r.refusedKeys[term] = kind
				r.mu.Unlock()
				return
			}
		}
		select {
		case <-done:
			return
		case <-wake:
		}
	}
}

func (r *relay) keysChangeLocked() <-chan struct{} {
	if r.keysChange == nil {
		r.keysChange = make(chan struct{})
	}
	return r.keysChange
}

func (r *relay) freshKey(ctx context.Context, k helper.KeptKey) (helper.KeptKey, bool) {
	if k.Account != "" {
		return helper.KeptKey{}, false
	}
	if !r.isAttached() {
		nk, ok := r.readAgain(ctx, k)
		if !ok || nk.Key == k.Key {
			return helper.KeptKey{}, false
		}
		return nk, true
	}
	timer := time.NewTimer(keyRefusedWait)
	defer timer.Stop()
	for {
		r.mu.Lock()
		changed := r.keysChangeLocked()
		r.mu.Unlock()
		if nk, ok := r.keyOfTerm(k.Term, k.Kind); ok && nk.Key != "" && nk.Key != k.Key {
			return nk, true
		}
		select {
		case <-changed:
		case <-timer.C:
			return helper.KeptKey{}, false
		case <-ctx.Done():
			return helper.KeptKey{}, false
		}
	}
}

type againOn401 struct {
	r    *relay
	k    helper.KeptKey
	base http.RoundTripper
	put  func(h http.Header, key string)
}

func (t againOn401) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	t.r.keyRefused(t.k)
	if req.Body != nil && req.GetBody == nil {
		return resp, nil
	}
	nk, ok := t.r.freshKey(req.Context(), t.k)
	if !ok {
		return resp, nil
	}
	again := req.Clone(req.Context())
	if req.GetBody != nil {
		body, err := req.GetBody()
		if err != nil {
			return resp, nil
		}
		again.Body = body
	}
	_ = resp.Body.Close()
	t.put(again.Header, nk.Key)
	return t.base.RoundTrip(again)
}

func putGatewayKey(h http.Header, key string) { h.Set("Authorization", "Bearer "+key) }
