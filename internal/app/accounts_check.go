package app

import (
	"context"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
)

func keepFault(short, err error) error {
	if f, ok := analytics.FailureOf(err); ok {
		return analytics.WrapFailure(short, f.Count)
	}
	return short
}

func testFailed(line string, why func(*reportpb.Usage)) (AccountTest, error) {
	return AccountTest{Line: line}, analytics.NewFailure(line, why)
}

func testFailedWith(err error) (AccountTest, error) {
	return AccountTest{Line: err.Error()}, err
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
