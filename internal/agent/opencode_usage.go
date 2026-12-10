package agent

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type OpencodeUsageReader interface {
	UsageLimits(context.Context) ([]core.UsageLimit, error)
}

var _ OpencodeUsageReader = (*OpencodeServer)(nil)

type opencodeUsageInfo struct {
	Go *struct {
		Rolling opencodeUsageMeter `json:"rolling"`
		Weekly  opencodeUsageMeter `json:"weekly"`
		Monthly opencodeUsageMeter `json:"monthly"`
	} `json:"go"`
}

type opencodeUsageMeter struct {
	Percent  float64 `json:"percent"`
	Limited  bool    `json:"limited"`
	ResetsAt int64   `json:"resetsAt"`
}

func (s *OpencodeServer) UsageLimits(ctx context.Context) ([]core.UsageLimit, error) {
	q := ""
	if s.launch.Dir != "" {
		q = "?location%5Bdirectory%5D=" + url.QueryEscape(s.launch.Dir)
	}
	var info *opencodeUsageInfo
	if err := s.call(ctx, http.MethodGet, "/api/experimental/usage/limits"+q, nil, &opencodeData{Data: &info}); err != nil {
		return nil, err
	}
	if info == nil || info.Go == nil {
		return nil, nil
	}
	return []core.UsageLimit{
		opencodeUsageLimit("session", info.Go.Rolling),
		opencodeUsageLimit("weekly_all", info.Go.Weekly),
		opencodeUsageLimit("monthly", info.Go.Monthly),
	}, nil
}

func opencodeUsageLimit(kind string, meter opencodeUsageMeter) core.UsageLimit {
	l := core.UsageLimit{Kind: kind, Percent: min(100, max(0, meter.Percent))}
	if meter.ResetsAt > 0 {
		l.ResetsAt = time.UnixMilli(meter.ResetsAt)
	}
	return l
}
