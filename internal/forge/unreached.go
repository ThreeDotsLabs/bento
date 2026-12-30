package forge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/httppool"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type Unreached struct {
	Host   string
	From   string
	Err    error
	Waited time.Duration
}

func (e *Unreached) Error() string {
	host := (&Error{Host: e.Host}).HostName()
	if e.TimedOut() {
		if s := int(e.Waited.Round(time.Second) / time.Second); s > 1 {
			return fmt.Sprintf("%s didn't answer in %d seconds.", host, s)
		}
		return host + " didn't answer in time."
	}
	return host + " didn't answer from " + cmp.Or(e.From, "this Mac") + ": " + said.Of(e.Err) + "."
}

func (e *Unreached) Unwrap() error { return e.Err }

func (e *Unreached) TimedOut() bool {
	var t interface{ Timeout() bool }
	return httppool.Lost(e.Err) || errors.Is(e.Err, context.DeadlineExceeded) || (errors.As(e.Err, &t) && t.Timeout())
}

func NotAnswered(ctx context.Context, host, from string, err error, start time.Time) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return ctx.Err()
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) && !errors.Is(err, context.DeadlineExceeded) {
		err = errors.Join(err, context.DeadlineExceeded)
	}
	return &Unreached{Host: host, From: from, Err: err, Waited: time.Since(start)}
}

func (e *Error) Limited(get func(string) string, now time.Time) *Error {
	retry := get("Retry-After")
	left := cmp.Or(get("X-RateLimit-Remaining"), get("RateLimit-Remaining"))
	if e.Status != 429 && (e.Status != 403 || (left != "0" && retry == "")) {
		return e
	}
	e.RateLimited = true
	if n, err := strconv.Atoi(strings.TrimSpace(retry)); err == nil && n >= 0 {
		e.Until = now.Add(time.Duration(n) * time.Second)
	} else if n, err := strconv.ParseInt(strings.TrimSpace(cmp.Or(get("X-RateLimit-Reset"), get("RateLimit-Reset"))), 10, 64); err == nil && n > 0 {
		e.Until = time.Unix(n, 0)
	}
	return e
}
