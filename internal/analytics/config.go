package analytics

import (
	"context"
	"errors"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Config struct {
	Files          files.FS
	Dir            string
	Send           Sender
	Now            func() time.Time
	Version        *reportpb.Version
	OS             reportpb.OperatingSystem
	Environment    func(context.Context) *reportpb.Environment
	EnvironmentNow func() *reportpb.Environment
	Settings       func(context.Context) *reportpb.SettingsInUse
	SetUpAlready   func() bool
}

func (c Config) withDefaults() Config {
	if c.Now == nil {
		c.Now = time.Now
	}
	return c
}

type Sender interface {
	Send(ctx context.Context, rep *reportpb.Report) error
}

var ErrTryLater = errors.New("the report can't be taken now")

func Off(getenv func(string) string) string {
	switch v := getenv("DO_NOT_TRACK"); {
	case v != "" && v != "0" && v != "false":
		return "DO_NOT_TRACK"
	}
	if getenv("BENTO_ANALYTICS") == "0" {
		return "BENTO_ANALYTICS=0"
	}
	if v := getenv("CI"); v != "" && v != "0" && v != "false" {
		return "CI"
	}
	return ""
}
