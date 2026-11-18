package agent

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"golang.org/x/net/websocket"
)

type codexBridgeFrame struct {
	ID       uint64         `json:"id,omitempty"`
	Op       string         `json:"op,omitempty"`
	Text     string         `json:"text,omitempty"`
	Images   []string       `json:"images,omitempty"`
	Snapshot *CodexSnapshot `json:"snapshot,omitempty"`
	Commands []string       `json:"commands,omitempty"`
	Error    string         `json:"error,omitempty"`
}

type codexRemote struct {
	conn     *websocket.Conn
	writeMu  sync.Mutex
	mu       sync.Mutex
	next     uint64
	pending  map[uint64]chan codexBridgeFrame
	snapshot CodexSnapshot
	done     chan struct{}
	closed   sync.Once
}

func (r *Receiver) CodexController(pane core.ID) (CodexController, bool) {
	r.mu.Lock()
	b, ok := r.codexControls[pane]
	r.mu.Unlock()
	return b, ok && b.Snapshot().Connected
}

func (r *Receiver) serveCodexControl(w http.ResponseWriter, req *http.Request, pane core.ID) {
	server := websocket.Server{Handshake: func(*websocket.Config, *http.Request) error { return nil }, Handler: func(conn *websocket.Conn) {
		conn.MaxPayloadBytes = 16 << 20
		b := &codexRemote{conn: conn, done: make(chan struct{}), pending: map[uint64]chan codexBridgeFrame{}, snapshot: CodexSnapshot{ContextUsed: -1}}
		r.mu.Lock()
		parts := strings.Split(strings.Trim(req.URL.Path, "/"), "/")
		if len(parts) != 3 || r.hooks[parts[1]] != pane {
			r.mu.Unlock()
			_ = conn.Close()
			return
		}
		if r.codexControls == nil {
			r.codexControls = map[core.ID]*codexRemote{}
		}
		previous := r.codexControls[pane]
		r.codexControls[pane] = b
		r.mu.Unlock()
		if previous != nil {
			_ = previous.Close()
		}
		defer func() {
			_ = b.Close()
			r.mu.Lock()
			if r.codexControls[pane] == b {
				delete(r.codexControls, pane)
			}
			r.mu.Unlock()
			if r.onEvent != nil {
				r.onEvent()
			}
		}()
		for {
			var msg codexBridgeFrame
			if err := websocket.JSON.Receive(conn, &msg); err != nil {
				return
			}
			b.mu.Lock()
			if msg.Snapshot != nil {
				b.snapshot = *msg.Snapshot
			}
			pending := b.pending[msg.ID]
			b.mu.Unlock()
			if msg.ID != 0 && pending != nil {
				select {
				case pending <- msg:
				default:
				}
			}
			if msg.Snapshot != nil && r.onEvent != nil {
				r.onEvent()
			}
		}
	}}
	server.ServeHTTP(w, req)
}

func (b *codexRemote) Snapshot() CodexSnapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.snapshot
}

func (b *codexRemote) request(ctx context.Context, msg codexBridgeFrame) (codexBridgeFrame, error) {
	b.mu.Lock()
	b.next++
	msg.ID = b.next
	wait := make(chan codexBridgeFrame, 1)
	b.pending[msg.ID] = wait
	b.mu.Unlock()
	defer func() { b.mu.Lock(); delete(b.pending, msg.ID); b.mu.Unlock() }()
	if err := codexWriteLock(ctx, &b.writeMu); err != nil {
		return codexBridgeFrame{}, err
	}
	stop := codexWriteDeadline(ctx, b.conn)
	err := websocket.JSON.Send(b.conn, msg)
	stop()
	b.writeMu.Unlock()
	if err != nil {
		if ctx.Err() != nil {
			return codexBridgeFrame{}, ctx.Err()
		}
		return codexBridgeFrame{}, fmt.Errorf("sending to Codex inside its sandbox: %w", err)
	}
	select {
	case <-ctx.Done():
		return codexBridgeFrame{}, ctx.Err()
	case <-b.done:
		return codexBridgeFrame{}, errors.New("Codex's sandbox control connection closed; the operation was not replayed")
	case reply := <-wait:
		if reply.Error != "" {
			return reply, errors.New(reply.Error)
		}
		return reply, nil
	}
}

func (b *codexRemote) Deliver(ctx context.Context, text string, images ...string) error {
	_, err := b.request(ctx, codexBridgeFrame{Op: "deliver", Text: text, Images: images})
	return err
}

func (b *codexRemote) BackgroundCommands(ctx context.Context) ([]string, error) {
	reply, err := b.request(ctx, codexBridgeFrame{Op: "background"})
	return reply.Commands, err
}

func (b *codexRemote) Close() error {
	var err error
	b.closed.Do(func() {
		b.mu.Lock()
		b.snapshot.Connected = false
		b.mu.Unlock()
		close(b.done)
		err = b.conn.Close()
	})
	return err
}

func RunCodexControl(ctx context.Context, hookURL string, backend CodexController) error {
	endpoint := strings.Replace(strings.Replace(hookURL, "https://", "wss://", 1), "http://", "ws://", 1) + "/codex-control"
	config, err := websocket.NewConfig(endpoint, hookURL)
	if err != nil {
		return err
	}
	config.Dialer = &net.Dialer{Timeout: 10 * time.Second}
	conn, err := websocket.DialConfig(config)
	if err != nil {
		return fmt.Errorf("connecting Codex's sandbox controls: %w", err)
	}
	defer conn.Close()
	conn.MaxPayloadBytes = 16 << 20
	var writeMu sync.Mutex
	send := func(msg codexBridgeFrame) error {
		if err := codexWriteLock(ctx, &writeMu); err != nil {
			return err
		}
		defer writeMu.Unlock()
		stop := codexWriteDeadline(ctx, conn)
		defer stop()
		return websocket.JSON.Send(conn, msg)
	}
	snapshot := backend.Snapshot()
	if err := send(codexBridgeFrame{Snapshot: &snapshot}); err != nil {
		return err
	}
	ended := make(chan struct{})
	defer close(ended)
	crash.Go("reporting sandboxed Codex's session", func() {
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ended:
				return
			case <-ctx.Done():
				_ = conn.Close()
				return
			case <-tick.C:
				current := backend.Snapshot()
				if current != snapshot {
					snapshot = current
					if send(codexBridgeFrame{Snapshot: &current}) != nil {
						_ = conn.Close()
						return
					}
				}
			}
		}
	})
	for {
		var msg codexBridgeFrame
		if err := websocket.JSON.Receive(conn, &msg); err != nil {
			return err
		}
		if msg.ID == 0 {
			return errors.New("invalid sandbox control request")
		}
		reply := codexBridgeFrame{ID: msg.ID}
		callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		switch msg.Op {
		case "deliver":
			err = backend.Deliver(callCtx, msg.Text, msg.Images...)
		case "background":
			reply.Commands, err = backend.BackgroundCommands(callCtx)
		default:
			err = errors.New("unsupported sandbox control operation")
		}
		cancel()
		if err != nil {
			reply.Error = err.Error()
		}
		if err := send(reply); err != nil {
			return err
		}
	}
}

func codexWriteLock(ctx context.Context, mu *sync.Mutex) error {
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if mu.TryLock() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

func codexWriteDeadline(ctx context.Context, conn *websocket.Conn) func() {
	deadline := time.Now().Add(30 * time.Second)
	if end, ok := ctx.Deadline(); ok && end.Before(deadline) {
		deadline = end
	}
	_ = conn.SetWriteDeadline(deadline)
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { _ = conn.SetWriteDeadline(time.Now()); close(done) })
	return func() {
		if !stop() {
			<-done
		}
		_ = conn.SetWriteDeadline(time.Time{})
	}
}
