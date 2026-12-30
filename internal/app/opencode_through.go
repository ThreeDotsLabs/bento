package app

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/httpsroute"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/httppool"
)

const opencodeTokensFor = time.Minute

func (a *App) macOpencodeAccess(ctx context.Context, id string, fresh bool) (string, error) {
	now := a.clock()
	return a.keys.carriedSignIns.Access(ctx, id, fresh, now, now.Add(opencodeTokensFor), a.ExportOpencodeCredentials, a.opencodeMacLaunch())
}

func (a *App) carryOwnSignIns(paneID core.ID, hosts []string) {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	if len(hosts) == 0 {
		delete(a.keys.carried, paneID)
		return
	}
	if a.keys.carried == nil {
		a.keys.carried = map[core.ID][]string{}
	}
	a.keys.carried[paneID] = hosts
}

func (a *App) carriesOwnSignInAt(paneID core.ID, host string) bool {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	for _, h := range a.keys.carried[paneID] {
		if strings.EqualFold(h, host) {
			return true
		}
	}
	return false
}

func carriedHosts(kind core.AgentKind) []string {
	var out []string
	for _, hosts := range agent.ThroughBentoHosts(kind) {
		out = append(out, hosts...)
	}
	return out
}

func (a *App) openThroughBento(host string, conn net.Conn) {
	ca, err := a.agentCA().shared()
	if err != nil {
		conn.Close()
		return
	}
	httpsroute.Open(ca, host, conn, a.throughBentoHandler(host, httppool.PassThrough()))
}

func (a *App) throughBentoHandler(host string, base http.RoundTripper) http.Handler {
	var to *url.URL
	if u, ok := a.Accounts.OpenedURL[host]; ok {
		to, _ = url.Parse(u)
	}
	return agent.ThroughBentoHandler(host, to, base, a.macOpencodeAccess, proxyRefuse)
}

func (a *App) carriedTokens() []agent.CarriedToken {
	t, _ := a.keys.carriedSignIns.Tokens()
	return t
}
