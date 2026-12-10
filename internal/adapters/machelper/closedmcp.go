package machelper

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

func mcpOf(c net.Conn, br *bufio.Reader) (token, server string, ok bool) {
	token, path, ok := routeOf(c, br, strings.TrimSuffix(agent.MCPProxyPath, "/"))
	if !ok {
		return "", "", false
	}
	server = strings.TrimPrefix(path, "/")
	return token, server, server != "" && !strings.Contains(server, "/")
}

const maxMCPBody = 4 << 20

func (r *relay) mcpFor(token, server string) (helper.KeptMCP, bool) {
	term, _ := r.keptOf(token)
	if term == "" {
		return helper.KeptMCP{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.mcp[term+"\x00"+server]
	return m, ok
}

func mcpCall(br *bufio.Reader, m helper.KeptMCP) (raw []byte, answer bool, tool string) {
	var rec bytes.Buffer
	req, err := http.ReadRequest(bufio.NewReader(io.TeeReader(br, &rec)))
	if err != nil {
		return rec.Bytes(), false, ""
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, maxMCPBody+1))
	if err != nil || len(body) > maxMCPBody {
		return rec.Bytes(), false, ""
	}
	if req.Method != http.MethodPost {
		return rec.Bytes(), true, ""
	}
	var msg struct {
		Method string `json:"method"`
		Params struct {
			Name string `json:"name"`
		} `json:"params"`
	}
	if json.Unmarshal(body, &msg) != nil {
		return rec.Bytes(), false, ""
	}
	if msg.Method != "tools/call" {
		return rec.Bytes(), true, ""
	}
	if m.GitHub {
		return rec.Bytes(), false, msg.Params.Name
	}
	for _, t := range m.Tools {
		if t.Name == msg.Params.Name {
			return rec.Bytes(), t.Runs || t.Off, t.Name
		}
	}
	return rec.Bytes(), false, msg.Params.Name
}

func (r *relay) tierHolds(m helper.KeptMCP, tool string) bool {
	var handed *helper.KeptTool
	for i := range m.Tools {
		if m.Tools[i].Name == tool {
			handed = &m.Tools[i]
		}
	}
	if handed == nil || !handed.Runs {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tools, err := r.mcpProxy().ListTools(ctx, mcpTarget(m))
	if err != nil {
		return false
	}
	for _, t := range tools {
		if t.Name == tool {
			return int(t.Tier) == handed.Tier
		}
	}
	return false
}

func mcpTarget(m helper.KeptMCP) mcp.Target {
	return mcp.Target{Caller: m.Term, Server: mcp.Server{Name: m.Name, Transport: mcp.HTTP, URL: m.URL, Headers: m.Headers}, Hold: true, GitHub: m.GitHub}
}

func (r *relay) serveMCP(c net.Conn, raw []byte, m helper.KeptMCP) {
	ctx, done := r.answering(c)
	defer done()
	t := mcpTarget(m)
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			r.mcpProxy().Serve(w, req.WithContext(ctx), t)
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}
	srv.SetKeepAlivesEnabled(false)
	_ = srv.Serve(&oneListener{c: &prefixed{Conn: c, r: io.MultiReader(bytes.NewReader(raw), c)}})
}

func (r *relay) mcpProxy() *mcp.Proxy {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.mcpp == nil {
		r.mcpp = &mcp.Proxy{Creds: &mcp.Credentials{Store: &mcp.MemoryStore{}}, Holder: closedHolder{r}, Tools: &mcp.Tools{},
			HTTP: &http.Client{Transport: &http.Transport{Proxy: nil, ForceAttemptHTTP2: true}}}
	}
	return r.mcpp
}

type closedHolder struct{ r *relay }

func (h closedHolder) Decide(t mcp.Target, tool mcp.Tool) mcp.Decision {
	h.r.mu.Lock()
	m, ok := h.r.mcp[t.Caller+"\x00"+t.Server.Name]
	h.r.mu.Unlock()
	if ok {
		for _, k := range m.Tools {
			if k.Name == tool.Name {
				return mcp.Decision{Off: k.Off, Refusal: k.Refusal, Runs: k.Runs, Why: k.Why}
			}
		}
	}
	return mcp.Decision{}
}

func (h closedHolder) Hold(ctx context.Context, c mcp.Call, wait mcp.Waiting) mcp.Outcome {
	wait("Waiting for you in bento: approve the call of " + c.Target.Server.Name + " · " + c.Tool.Name + " when bento opens")
	<-ctx.Done()
	return mcp.Outcome{Text: "bento is closed: the call wasn't run", Decision: "waited for bento"}
}

func (h closedHolder) SignIn(ctx context.Context, t mcp.Target, _ string, wait mcp.Waiting) error {
	wait("Waiting for you in bento: sign in to " + t.Server.Name + " when bento opens")
	<-ctx.Done()
	return ctx.Err()
}

func (h closedHolder) Read(ctx context.Context, c mcp.Call, wait mcp.Waiting) error {
	wait("Waiting for you in bento: " + c.Target.Server.Name + " · " + c.Tool.Name + " when bento opens")
	<-ctx.Done()
	return ctx.Err()
}

func mcpOfKeys(ks *remenvv1.KeptKeys) []helper.KeptMCP {
	var out []helper.KeptMCP
	for _, m := range ks.GetMcp() {
		k := helper.KeptMCP{Term: m.GetTerminalId(), Name: m.GetName(), URL: m.GetUrl(), Headers: m.GetHeaders(), GitHub: m.GetGithub()}
		for _, t := range m.GetTools() {
			k.Tools = append(k.Tools, helper.KeptTool{Name: t.GetName(), Off: t.GetOff(), Refusal: t.GetRefusal(), Runs: t.GetRuns(), Why: t.GetWhy(), Tier: int(t.GetTier())})
		}
		out = append(out, k)
	}
	return out
}

func keptMCPs(ms []helper.KeptMCP) []*remenvv1.KeptMCP {
	var out []*remenvv1.KeptMCP
	for _, m := range ms {
		k := &remenvv1.KeptMCP{TerminalId: m.Term, Name: m.Name, Url: m.URL, Headers: m.Headers, Github: m.GitHub}
		for _, t := range m.Tools {
			k.Tools = append(k.Tools, &remenvv1.KeptTool{Name: t.Name, Off: t.Off, Refusal: t.Refusal, Runs: t.Runs, Why: t.Why, Tier: int32(t.Tier)})
		}
		out = append(out, k)
	}
	return out
}

type prefixed struct {
	net.Conn
	r io.Reader
}

func (p *prefixed) Read(b []byte) (int, error) { return p.r.Read(b) }

type oneListener struct {
	mu   sync.Mutex
	c    net.Conn
	done chan struct{}
}

func (l *oneListener) Accept() (net.Conn, error) {
	l.mu.Lock()
	c := l.c
	l.c = nil
	if l.done == nil {
		l.done = make(chan struct{})
	}
	done := l.done
	l.mu.Unlock()
	if c != nil {
		return &closeNote{Conn: c, done: done}, nil
	}
	<-done
	return nil, net.ErrClosed
}

func (l *oneListener) Close() error   { return nil }
func (l *oneListener) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)} }

type closeNote struct {
	net.Conn
	once sync.Once
	done chan struct{}
}

func (c *closeNote) Close() error {
	c.once.Do(func() { close(c.done) })
	return c.Conn.Close()
}
