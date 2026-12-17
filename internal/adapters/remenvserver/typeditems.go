package remenvserver

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/paste"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const typedKept = 64

type typedItems struct {
	ids []string
}

func (k *typedItems) seen(id string) bool { return slices.Contains(k.ids, id) }

func (k *typedItems) add(id string) {
	k.ids = append(k.ids, id)
	if len(k.ids) > typedKept {
		k.ids = slices.Delete(k.ids, 0, len(k.ids)-typedKept)
	}
}

const typedInputWait = 10 * time.Second

var errHandingOver = errors.New("the server is handing over: nothing was typed")

const typedPasteWait = 2 * time.Second

func (t *terminal) asksForPaste() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.modes.bracketedPaste()
}

func (t *terminal) handing() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.pause != nil
}

func (t *terminal) awaitInput(wake chan struct{}, d time.Duration) error {
	deadline := time.NewTimer(d)
	defer deadline.Stop()
	for !t.asksForPaste() {
		if t.handing() {
			return errHandingOver
		}
		select {
		case <-wake:
		case <-t.done:
			return nil
		case <-deadline.C:
			return nil
		}
	}
	return nil
}

func (t *terminal) printed() uint64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.total
}

func (t *terminal) awaitOutput(wake chan struct{}, mark uint64, d time.Duration) {
	deadline := time.NewTimer(d)
	defer deadline.Stop()
	for t.printed() <= mark {
		select {
		case <-wake:
		case <-t.done:
			return
		case <-deadline.C:
			return
		}
	}
}

var keysSlow = func() *atomic.Int64 {
	var v atomic.Int64
	v.Store(int64(time.Second))
	return &v
}()

func (t *terminal) typeKeys(s *Server, keys []byte) error {
	start := time.Now()
	t.typing.Lock()
	locked := time.Now()
	_, err := t.pty.Write(keys)
	t.typing.Unlock()
	if err == nil && !onlyReplies(keys) {
		t.keysOut.CompareAndSwap(0, time.Now().UnixNano())
	}
	if took := time.Since(start); took > time.Duration(keysSlow.Load()) && s.Log != nil {
		s.Log.Printf("terminal %s: %d bytes of keys took %s: %s waiting for an item being typed there, %s for its program to read them",
			t.id, len(keys), took.Round(time.Millisecond), locked.Sub(start).Round(time.Millisecond), time.Since(locked).Round(time.Millisecond))
	}
	return err
}

func (t *terminal) answered(s *Server, now time.Time) {
	at := t.keysOut.Swap(0)
	if at == 0 || s.Log == nil {
		return
	}
	if wait := now.Sub(time.Unix(0, at)); wait > time.Duration(keysSlow.Load()) {
		s.Log.Printf("terminal %s: its program answered keys after %s", t.id, wait.Round(time.Millisecond))
	}
}

func (x terminalService) Type(_ context.Context, r *remenvv1.TypeRequest) (*remenvv1.TypeReply, error) {
	if !remenv.ValidItemID(r.GetItem()) {
		return nil, status.Error(codes.InvalidArgument, "an item's id is 1 to 64 letters, digits, - or _")
	}
	size := 0
	for _, p := range r.GetParts() {
		size += len(p)
	}
	if size > remenv.MaxTypedItem {
		return nil, status.Errorf(codes.InvalidArgument, "an item of %d bytes: at most %d", size, remenv.MaxTypedItem)
	}
	for i, p := range r.GetParts() {
		if !(i == 0 && paste.Safe(string(p)) || i == len(r.GetParts())-1 && string(p) == "\r") {
			return nil, status.Error(codes.InvalidArgument, "an item is one bracketed paste of plain text, then Return")
		}
	}
	t, ok := x.s.terminal(r.GetId())
	if !ok {
		return nil, status.Error(codes.NotFound, "no such terminal")
	}
	if done, _ := t.exited(); done {
		return nil, status.Error(codes.FailedPrecondition, "its program ended")
	}
	t.typing.Lock()
	defer t.typing.Unlock()
	if t.typed.seen(r.GetItem()) {
		return &remenvv1.TypeReply{Typed: false}, nil
	}
	var mark uint64
	wake := t.subscribe()
	defer t.detach(wake)
	if err := t.awaitInput(wake, typedInputWait); err != nil {
		return nil, status.Error(codes.Unavailable, err.Error())
	}
	for i, p := range r.GetParts() {
		if i > 0 {
			t.awaitOutput(wake, mark, typedPasteWait)
		}
		mark = t.printed()
		if _, err := t.pty.Write(p); err != nil {
			return nil, status.Error(codes.Aborted, err.Error())
		}
	}
	t.typed.add(r.GetItem())
	return &remenvv1.TypeReply{Typed: true}, nil
}
