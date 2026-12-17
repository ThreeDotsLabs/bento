package app

import (
	"context"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

const freshTimeout = 30 * time.Second

type freshAnswer struct {
	value   string
	at      time.Time
	problem string
}

func (a *App) freshArgs(ctx context.Context, s *sandboxStart, build *sandbox.BuildRequest, update func(func(*core.PaneSandbox))) {
	if build == nil {
		return
	}
	for _, f := range s.sb.Image.Fresh {
		if f.Arg == "" || f.Run == "" {
			continue
		}
		value := a.freshValue(ctx, s, f, update)
		if value == "" {
			continue
		}
		if build.Args == nil {
			build.Args = map[string]string{}
		}
		build.Args[f.Arg] = value
	}
}

func (a *App) freshValue(ctx context.Context, s *sandboxStart, f core.ImageFresh, update func(func(*core.PaneSandbox))) string {
	key := string(s.sp.ID) + "\x00" + f.Arg + "\x00" + f.Run
	now := a.now()
	if ans, ok := a.freshCached(key); ok && now.Sub(ans.at) < sandbox.FreshPeriod(f.Every) {
		return ans.value
	}
	if !s.settings.Granted(core.GrantCommand, s.sp.ID, s.sp.Repo(), f.Run) ||
		spacesettings.AllowedSandbox(s.sp, s.settings, core.Sandbox{Image: core.SandboxImage{Fresh: []core.ImageFresh{f}}}) != nil {
		ans, _ := a.freshCached(key)
		return ans.value
	}
	update(func(p *core.PaneSandbox) { p.Progress = "Checking whether " + f.Arg + " is still current" })
	value, err := once(&a.sbx.flight, "fresh:"+key, func() (string, error) {
		runCtx, cancel := context.WithTimeout(ctx, freshTimeout)
		defer cancel()
		out, err := a.macCommands().Command(runCtx, expandPath(a.Files, s.sp.Path), f.Run)
		if err != nil {
			return "", err
		}
		return sandbox.FreshValue(out)
	})
	previous, _ := a.freshCached(key)
	ans := freshAnswer{value: value, at: now}
	if err != nil {
		ans.value, ans.problem = previous.value, err.Error()
	}
	a.sbx.mu.Lock()
	if a.sbx.fresh == nil {
		a.sbx.fresh = map[string]freshAnswer{}
	}
	a.sbx.fresh[key] = ans
	a.sbx.mu.Unlock()
	return ans.value
}

func (a *App) freshCached(key string) (freshAnswer, bool) {
	a.sbx.mu.Lock()
	defer a.sbx.mu.Unlock()
	ans, ok := a.sbx.fresh[key]
	return ans, ok
}

func (a *App) FreshChecks(spaceID core.ID, sb core.Sandbox) []core.FreshCheck {
	var out []core.FreshCheck
	for _, f := range sb.Image.Fresh {
		c := core.FreshCheck{Arg: f.Arg, Run: f.Run}
		if ans, ok := a.freshCached(string(spaceID) + "\x00" + f.Arg + "\x00" + f.Run); ok {
			c.Value, c.At, c.Problem = ans.value, ans.at, ans.problem
		}
		out = append(out, c)
	}
	return out
}
