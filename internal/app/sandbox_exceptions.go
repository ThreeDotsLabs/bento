package app

import (
	"context"
	"net"
	"strings"
	"time"
)

type exceptionStatus struct {
	text     string
	at       time.Time
	checking bool
}

func (a *App) ExceptionStatus(addr string) string {
	host, port, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return ""
	}
	if host == "host.docker.internal" || host == "localhost" {
		host = "127.0.0.1"
	}
	if a.sbx.exceptions == nil {
		a.sbx.exceptions = map[string]*exceptionStatus{}
	}
	st := a.sbx.exceptions[addr]
	if st == nil {
		st = &exceptionStatus{}
		a.sbx.exceptions[addr] = st
	}
	if !st.checking && a.now().Sub(st.at) > 30*time.Second {
		st.checking = true
		target := net.JoinHostPort(host, port)
		a.background(func() {
			text := "no answer"
			if c, err := net.DialTimeout("tcp", target, 1500*time.Millisecond); err == nil {
				_ = c.Close()
				text = "reachable"
			}
			a.post(func() { st.text, st.at, st.checking = text, a.now(), false })
		})
	}
	return st.text
}

func listedHosts(ctx context.Context, names []string) []string {
	var out []string
	for _, n := range names {
		lctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		addrs, err := net.DefaultResolver.LookupNetIP(lctx, "ip4", n)
		cancel()
		if err == nil && len(addrs) > 0 {
			out = append(out, n+":"+addrs[0].Unmap().String())
		}
	}
	return out
}
