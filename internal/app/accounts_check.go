package app

import (
	"cmp"
	"context"
	"strings"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
)

func keepFault(short, err error) error {
	if f, ok := analytics.FailureOf(err); ok {
		return analytics.WrapFailure(short, f.Count)
	}
	return short
}

func errLine(err error) string {
	if text := strings.TrimSpace(err.Error()); !strings.Contains(text, "\n") {
		return said.Of(err)
	}
	return cmp.Or(said.Why(err.Error()), said.Of(err))
}

func testFailed(line string, why func(*reportpb.Usage)) (AccountTest, error) {
	return AccountTest{Line: line}, analytics.NewFailure(line, why)
}

func testFailedWith(err error) (AccountTest, error) {
	return AccountTest{Line: errLine(err), Output: testOutput(errOutput(err), secrets.Value{})}, err
}

func testOutput(out string, key secrets.Value) string {
	if strings.TrimSpace(out) == "" {
		return ""
	}
	out = strings.ReplaceAll(scrub(out, key), proxyStandIn, said.Hidden)
	return said.Scrub(remenv.KeptOutput(out))
}

func textBody(b []byte) string {
	if !utf8.Valid(b) || strings.ContainsRune(string(b), 0) {
		return ""
	}
	return string(b)
}

func (a *App) countCheck(err error) {
	if err == nil {
		a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Passed++ })
		return
	}
	if _, ok := analytics.FailureOf(err); !ok {
		err = analytics.WrapFailure(err, func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.Other++ })
	}
	a.Analytics.Error(analytics.WithActor(context.Background(), analytics.You), err)
}
