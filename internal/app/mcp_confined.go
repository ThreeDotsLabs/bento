package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/httpsroute"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
)

type confinedClients struct {
	mu sync.Mutex
	by map[string]*http.Client
}

func (a *App) mcpClientFor(t mcp.Target) *http.Client {
	if t.Server.Source != mcp.FromSandbox {
		return nil
	}
	rule, _ := a.tunnelRuleOfPane(core.ID(t.Caller))
	return a.mcpx.confined.client(rule)
}

func (a *App) tunnelRuleOfPane(pane core.ID) (tunnelRule, bool) {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	b, ok := a.keys.panes[pane]
	return b.net, ok
}

func (c *confinedClients) client(rule tunnelRule) *http.Client {
	key := fmt.Sprintf("%s|%q|%v", rule.Mode, rule.Except, rule.Ports)
	c.mu.Lock()
	defer c.mu.Unlock()
	if cl, ok := c.by[key]; ok {
		return cl
	}
	if c.by == nil {
		c.by = map[string]*http.Client{}
	}
	cl := confinedClient(rule)
	c.by[key] = cl
	return cl
}

func confinedClient(rule tunnelRule) *http.Client {
	dial := func(ctx context.Context, _, addr string) (net.Conn, error) {
		host, ps, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		port, err := strconv.Atoi(ps)
		if err != nil {
			return nil, err
		}
		conn, err := rule.Dial(ctx, host, port)
		if errors.Is(err, httpsroute.ErrBeyondSandbox) {
			return nil, &mcp.OutOfReach{Words: httpsroute.NotOpened("bento", host, port, err)}
		}
		return conn, err
	}
	return &http.Client{
		Transport: &http.Transport{Proxy: nil, DialContext: dial, ForceAttemptHTTP2: true,
			TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: 90 * time.Second, MaxIdleConnsPerHost: 4},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
