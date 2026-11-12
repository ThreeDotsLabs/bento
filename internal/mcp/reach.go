package mcp

import (
	"context"
	"net"
	"net/url"
	"time"
)

type Reach struct {
	Answers bool
	Addr    string
	At      time.Time
}

func CheckReach(ctx context.Context, rawURL string, now time.Time) Reach {
	u, err := url.Parse(Shown(rawURL))
	if err != nil || u.Host == "" {
		return Reach{Answers: true, At: now}
	}
	addr := u.Host
	if u.Port() == "" {
		port := "443"
		if u.Scheme == "http" {
			port = "80"
		}
		addr = net.JoinHostPort(u.Hostname(), port)
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	c, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return Reach{Addr: u.Host, At: now}
	}
	_ = c.Close()
	return Reach{Answers: true, Addr: u.Host, At: now}
}
