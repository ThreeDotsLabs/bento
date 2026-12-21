package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const opencodeCredsEvery = time.Minute

type opencodeCreds struct {
	creds   []agent.OpencodeCredential
	at      time.Time
	reading bool
}

func (a *App) tickOpencodeSignIns(now time.Time) {
	if a.ExportOpencodeCredentials == nil || a.opencodeCreds.reading {
		return
	}
	hand := a.State.Settings.OpencodeSignInBoxed
	type tab struct {
		srv        agent.OpencodeSignIns
		carried    bool
		copiesKeys bool
	}
	var to []tab
	for id, s := range a.sessions.each() {
		if s.exited || s.opencodeSignIns || !a.opencodeBoxed(id) {
			continue
		}
		srv, ok := s.codex.(agent.OpencodeSignIns)
		if !ok {
			continue
		}
		s.opencodeSignIns = true
		pl, _ := a.State.PlaceOfPane(id)
		to = append(to, tab{srv: srv, carried: pl.HoldsOpencodesOwnSignIn(), copiesKeys: pl.CopiesOpencodesKeys()})
	}
	if len(to) == 0 {
		return
	}
	creds, fresh := a.opencodeCreds.creds, now.Sub(a.opencodeCreds.at) < opencodeCredsEvery
	a.opencodeCreds.reading = true
	export := a.ExportOpencodeCredentials
	l := a.opencodeMacLaunch()
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		var err error
		if !fresh {
			creds, err = export(ctx, l)
			if err != nil {
				slog.Info("reading OpenCode's sign-ins on this Mac", "err", err)
			}
		}
		if err == nil {
			if !fresh {
				now := a.clock()
				a.keys.carriedSignIns.Keep(creds, now, now.Add(opencodeTokensFor))
			}
			browsers := agent.NotCopyable(creds)
			stands := agent.StandInsOf(creds)
			for _, t := range to {
				if n, err := t.srv.ForgetCopies(ctx, browsers); n > 0 || err != nil {
					slog.Info("taking copies of this Mac's OpenCode browser sign-ins back", "gone", n, "err", err)
				}
				if t.carried {
					if n, err := t.srv.GiveStandIns(ctx, stands); err != nil {
						slog.Info("giving OpenCode the stand-ins of this Mac's sign-ins", "gave", n, "err", err)
					}
				}
				if !t.copiesKeys {
					if n, err := t.srv.ForgetKeyCopies(ctx, agent.KeyIDs(creds)); n > 0 || err != nil {
						slog.Info("taking copies of this Mac's OpenCode keys back", "gone", n, "err", err)
					}
					continue
				}
				if !hand {
					continue
				}
				if n, err := t.srv.ImportCredentials(ctx, creds); err != nil {
					slog.Info("handing OpenCode's keys over", "took", n, "err", err)
				}
			}
		}
		a.post(func() {
			a.opencodeCreds.reading = false
			if !fresh && err == nil {
				a.opencodeCreds.creds, a.opencodeCreds.at = creds, a.now()
			}
		})
	})
}

func (a *App) opencodeBoxed(paneID core.ID) bool {
	return a.State.OpencodePane(paneID) && a.State.OpencodeBoxed(paneID)
}

func (a *App) opencodeMacLaunch() agent.Launch {
	home, _ := a.Files.UserHomeDir()
	return agent.Launch{Files: a.Files, AgentKind: core.AgentOpencode, Command: "opencode", Dir: home, Shell: a.Shell,
		HookURL: "http://127.0.0.1:1/hook/sign-ins"}
}
