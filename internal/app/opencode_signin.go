package app

import (
	"context"
	"log/slog"
	"slices"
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
		srv agent.OpencodeSignIns
		opencodeSignInsTo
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
		to = append(to, tab{srv: srv, opencodeSignInsTo: a.opencodeSignInsOf(id)})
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
			for _, t := range to {
				a.giveOpencodeSignIns(ctx, t.srv, t.opencodeSignInsTo, creds, true, hand)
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

type opencodeSignInsTo struct {
	carried    bool
	copiesKeys bool
	remEnv     core.ID
}

func (a *App) opencodeSignInsOf(id core.ID) opencodeSignInsTo {
	pl, _ := a.State.PlaceOfPane(id)
	t := opencodeSignInsTo{carried: pl.HoldsOpencodesOwnSignIn(), copiesKeys: pl.CopiesOpencodesKeys()}
	if _, wt, _, ok := a.State.Pane(id); ok {
		if h, ok := a.State.RemEnv(wt.RemEnv); ok && h.OpencodeSignIn != "" {
			t.remEnv = h.ID
		}
	}
	return t
}

func (a *App) opencodeSignInsFirst(paneID core.ID) func(context.Context, agent.OpencodeSignIns) {
	if !a.opencodeBoxed(paneID) {
		return nil
	}
	t, creds, hand := a.opencodeSignInsOf(paneID), slices.Clone(a.opencodeCreds.creds), a.State.Settings.OpencodeSignInBoxed
	export, l := a.ExportOpencodeCredentials, a.opencodeMacLaunch()
	read := export != nil && a.opencodeCreds.at.IsZero() && (t.carried || t.copiesKeys && hand)
	known := !a.opencodeCreds.at.IsZero()
	return func(ctx context.Context, srv agent.OpencodeSignIns) {
		if read {
			got, err := export(ctx, l)
			if err != nil {
				slog.Info("reading OpenCode's sign-ins on this Mac", "err", err)
			}
			creds, known = got, err == nil
		}
		a.giveOpencodeSignIns(ctx, srv, t, creds, known, hand)
	}
}

func (a *App) giveOpencodeSignIns(ctx context.Context, srv agent.OpencodeSignIns, t opencodeSignInsTo, creds []agent.OpencodeCredential, read, hand bool) {
	browsers := agent.NotCopyable(creds)
	stands := agent.StandInsOf(creds)
	var keep []string
	known := true
	switch {
	case t.remEnv != "":
		keep, known = a.remEnvOpencodeStandIn(ctx, srv, t.remEnv)
	case t.carried:
		keep, known = agent.StandInIDs(stands), read
	}
	if n, err := srv.ForgetCopies(ctx, browsers); n > 0 || err != nil {
		slog.Info("taking copies of this Mac's OpenCode browser sign-ins back", "gone", n, "err", err)
	}
	if t.carried {
		if n, err := srv.GiveStandIns(ctx, stands); err != nil {
			slog.Info("giving OpenCode the stand-ins of this Mac's sign-ins", "gave", n, "err", err)
		}
	}
	if known {
		if n, err := srv.ForgetStandInsBut(ctx, keep); n > 0 || err != nil {
			slog.Info("taking back the stand-ins of OpenCode sign-ins removed since", "gone", n, "err", err)
		}
	}
	if !t.copiesKeys {
		if n, err := srv.ForgetKeyCopies(ctx, agent.KeyIDs(creds)); n > 0 || err != nil {
			slog.Info("taking copies of this Mac's OpenCode keys back", "gone", n, "err", err)
		}
		return
	}
	if !hand {
		return
	}
	if n, err := srv.ImportCredentials(ctx, creds); err != nil {
		slog.Info("handing OpenCode's keys over", "took", n, "err", err)
	}
}
