package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const ChannelServerName = "bento-channel"

type ChannelMessage struct {
	Content string            `json:"content"`
	Meta    map[string]string `json:"meta,omitempty"`
}

type channelConn struct {
	ch    chan ChannelMessage
	conns int
}

func (r *Receiver) channel(pane core.ID) *channelConn {
	if r.channels == nil {
		r.channels = map[core.ID]*channelConn{}
	}
	c, ok := r.channels[pane]
	if !ok {
		c = &channelConn{ch: make(chan ChannelMessage, 64)}
		r.channels[pane] = c
	}
	return c
}

func (r *Receiver) ChannelConnected(pane core.ID) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.channels[pane]
	return ok && c.conns > 0
}

func (r *Receiver) SendChannel(pane core.ID, msg ChannelMessage) bool {
	r.mu.Lock()
	c, ok := r.channels[pane]
	connected := ok && c.conns > 0
	r.mu.Unlock()
	if !connected {
		return false
	}
	select {
	case c.ch <- msg:
		return true
	default:
		return false
	}
}

func (r *Receiver) serveChannel(w http.ResponseWriter, req *http.Request, pane core.ID) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	r.mu.Lock()
	c := r.channel(pane)
	c.conns++
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		c.conns--
		r.mu.Unlock()
		if r.onEvent != nil {
			r.onEvent()
		}
	}()
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	if r.onEvent != nil {
		r.onEvent()
	}
	enc := json.NewEncoder(w)
	keepAlive := time.NewTicker(20 * time.Second)
	defer keepAlive.Stop()
	for {
		resume := Wait(req.Context())
		select {
		case <-req.Context().Done():
			resume()
			return
		case msg := <-c.ch:
			resume()
			if err := enc.Encode(msg); err != nil {
				select {
				case c.ch <- msg:
				default:
				}
				return
			}
			flusher.Flush()
		case <-keepAlive.C:
			resume()
			if _, err := io.WriteString(w, "\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

const channelInstructions = "Messages from the bento channel are review comments the user wrote in bento's diff view " +
	"about lines of this repository, sometimes forwarded from GitHub pull request threads. Treat each one as a request " +
	"from the user: read the quoted lines and the comments, make the change, and say briefly what you did."

func RunChannel(in io.Reader, out io.Writer, url string) error {
	s := &channelServer{out: out, url: url, client: &http.Client{}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := false
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			s.write(map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": -32700, "message": "parse error"}})
			continue
		}
		isRequest := len(req.ID) > 0 && string(req.ID) != "null"
		switch req.Method {
		case "initialize":
			var p struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			_ = json.Unmarshal(req.Params, &p)
			version := p.ProtocolVersion
			if version == "" {
				version = "2025-06-18"
			}
			s.reply(req.ID, map[string]any{
				"protocolVersion": version,
				"capabilities": map[string]any{
					"experimental": map[string]any{"claude/channel": map[string]any{}},
				},
				"serverInfo":   map[string]any{"name": ChannelServerName, "version": "1"},
				"instructions": channelInstructions,
			})
		case "notifications/initialized":
			if !started && url != "" {
				started = true
				crash.Go("forwarding review messages", func() { s.pump(ctx) })
			}
		case "ping":
			s.reply(req.ID, map[string]any{})
		case "tools/list":
			s.reply(req.ID, map[string]any{"tools": []any{}})
		case "resources/list":
			s.reply(req.ID, map[string]any{"resources": []any{}})
		case "prompts/list":
			s.reply(req.ID, map[string]any{"prompts": []any{}})
		default:
			if isRequest {
				s.write(map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32601, "message": "method not found: " + req.Method}})
			}
		}
	}
	return sc.Err()
}

type channelServer struct {
	mu     sync.Mutex
	out    io.Writer
	url    string
	client *http.Client
}

func (s *channelServer) write(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.out.Write(append(b, '\n'))
}

func (s *channelServer) reply(id json.RawMessage, result any) {
	s.write(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

var metaKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func (s *channelServer) pump(ctx context.Context) {
	backoff := 200 * time.Millisecond
	for ctx.Err() == nil {
		err := s.stream(ctx)
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			backoff = 200 * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 5*time.Second)
	}
}

func (s *channelServer) stream(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		return err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("channel: HTTP %d", resp.StatusCode)
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var msg ChannelMessage
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			continue
		}
		meta := map[string]string{}
		for k, v := range msg.Meta {
			if metaKey.MatchString(k) {
				meta[k] = v
			}
		}
		s.write(map[string]any{"jsonrpc": "2.0", "method": "notifications/claude/channel", "params": map[string]any{"content": msg.Content, "meta": meta}})
	}
	return sc.Err()
}

func ChannelArgs(executable, hookURL string) []string {
	cfg := map[string]any{"mcpServers": map[string]any{
		ChannelServerName: map[string]any{
			"type":    "stdio",
			"command": executable,
			"args":    []string{"channel"},
			"env":     map[string]string{"BENTO_CHANNEL_URL": hookURL + "/channel"},
		},
	}}
	b, _ := json.Marshal(cfg)
	return []string{"--mcp-config", string(b), "--dangerously-load-development-channels", "server:" + ChannelServerName}
}
