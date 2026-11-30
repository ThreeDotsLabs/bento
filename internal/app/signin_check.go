package app

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
	"github.com/ThreeDotsLabs/bento/internal/usage"
)

const signInCheckFor = 10 * time.Second

type checkedSignIn struct {
	said   core.SignInChecked
	resets time.Time
	limit  string
	why    string
}

func (a *App) checkSignIn(ctx context.Context, acc core.Account, token secrets.Value) checkedSignIn {
	src := a.signInCheckSource(acc)
	if src == nil {
		return checkedSignIn{said: core.CheckCouldnt, why: "bento has no way to Anthropic here"}
	}
	ctx, cancel := context.WithTimeout(ctx, signInCheckFor)
	defer cancel()
	snap, err := src.FetchAs(ctx, usage.Credentials{AccessToken: token.Reveal()})
	return checkedFrom(snap, err)
}

func checkedFrom(snap core.UsageSnapshot, err error) checkedSignIn {
	var limited *usage.RateLimited
	switch {
	case err == nil:
		for _, l := range snap.Limits {
			if l.Percent >= 100 {
				return checkedSignIn{said: core.CheckAtLimit, resets: l.ResetsAt, limit: limitName(l)}
			}
		}
		return checkedSignIn{said: core.CheckWorks}
	case errors.As(err, &limited):
		return checkedSignIn{said: core.CheckWorks}
	case errors.Is(err, usage.ErrUnauthorized):
		return checkedSignIn{said: core.CheckRefused, why: "Anthropic refused it (401)"}
	case errors.Is(err, usage.ErrForbidden):
		return checkedSignIn{said: core.CheckWorks}
	}
	return checkedSignIn{said: core.CheckCouldnt, why: firstLine(err.Error())}
}

func limitName(l core.UsageLimit) string {
	switch l.Kind {
	case "session":
		return "5-hour"
	case "weekly_all":
		return "weekly"
	}
	if l.Scope != "" {
		return l.Scope + " weekly"
	}
	return l.Kind
}

func (a *App) signInCheckSource(core.Account) usage.AccountSource {
	if u, ok := a.Accounts.OpenedURL[anthropicHostName]; ok {
		return &usage.Fetcher{Client: &http.Client{Timeout: signInCheckFor}, BaseURL: u, Version: "2.1.332", Now: a.clock}
	}
	if a.AccountUsage != nil {
		return a.AccountUsage
	}
	return nil
}
