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
	if !a.State.Settings.OpencodeSignInBoxed || a.ExportOpencodeCredentials == nil || a.opencodeCreds.reading {
		return
	}
	var to []agent.OpencodeSignIns
	for id, s := range a.sessions.each() {
		if s.exited || s.opencodeSignIns || !a.opencodeBoxed(id) {
			continue
		}
		srv, ok := s.codex.(agent.OpencodeSignIns)
		if !ok {
			continue
		}
		s.opencodeSignIns = true
		to = append(to, srv)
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
			for _, srv := range to {
				if n, err := srv.ImportCredentials(ctx, creds); err != nil {
					slog.Info("handing OpenCode's sign-ins over", "took", n, "err", err)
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
	if !a.State.OpencodePane(paneID) {
		return false
	}
	_, wt, _, ok := a.State.Pane(paneID)
	return ok && (wt.RemEnv != "" || a.State.RunsSandboxed(paneID))
}

func (a *App) opencodeMacLaunch() agent.Launch {
	home, _ := a.Files.UserHomeDir()
	return agent.Launch{Files: a.Files, AgentKind: core.AgentOpencode, Command: "opencode", Dir: home, Shell: a.Shell,
		HookURL: "http://127.0.0.1:1/hook/sign-ins"}
}
