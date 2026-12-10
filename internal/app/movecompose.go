package app

import (
	"context"
	"log"
	"maps"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/compose"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

func hasComposeFile(fsys files.FS, root string) bool {
	return compose.HasFileIn(fsys.ReadDir, root)
}

func (a *App) moveDocker() compose.Docker {
	d := a.Docker
	if d.Files == nil {
		d.Files = a.Files
	}
	if env, ok := a.shellEnv.known(); ok {
		d.Environ = env
	}
	return d
}

func (a *App) composeFactsIn(d compose.Docker, root string) (services, volumes []string) {
	if !hasComposeFile(a.Files, root) {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cs, err := d.List(ctx)
	if err != nil {
		return nil, nil
	}
	up := compose.UpIn(cs, root)
	for _, p := range slices.Sorted(maps.Keys(up)) {
		services = append(services, up[p]...)
		if vs, err := d.Volumes(ctx, p); err == nil {
			volumes = append(volumes, vs...)
		}
	}
	return services, volumes
}

func (a *App) stopComposeIn(d compose.Docker, root string) {
	if !hasComposeFile(a.Files, root) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cs, err := d.List(ctx)
	if err != nil {
		return
	}
	for _, p := range slices.Sorted(maps.Keys(compose.UpIn(cs, root))) {
		if err := d.Run(ctx, "", []string{"compose", "--project-name", p, "stop"}, nil); err != nil {
			log.Printf("move: docker compose couldn't stop %s in %s: %v", p, root, err)
		}
	}
}

func (a *App) composeOf(wt core.Worktree) func(stop bool) (services, volumes []string) {
	dir := expandHome(a.Files, wt.Path)
	if wt.RemEnv == "" {
		docker := a.moveDocker()
		return func(stop bool) ([]string, []string) {
			if stop {
				a.stopComposeIn(docker, dir)
				return nil, nil
			}
			return a.composeFactsIn(docker, dir)
		}
	}
	h, ok := a.State.RemEnv(wt.RemEnv)
	_, remote, inside := remenv.SplitRemEnvPath(wt.Path)
	if !ok || !inside {
		return func(bool) ([]string, []string) { return nil, nil }
	}
	return func(stop bool) ([]string, []string) {
		up := a.remEnvComposeIn(h, remote, stop)
		return up.Services, up.Volumes
	}
}

func (a *App) remEnvComposeIn(h core.RemEnv, dir string, stop bool) remenv.ComposeUp {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	api, hello, release, err := a.remEnvAPIFresh(ctx, h)
	if err != nil {
		return remenv.ComposeUp{}
	}
	defer release()
	if _, lacks := remenvapi.Lacks(hello.Capabilities, remenvv1.RemEnv_Compose_FullMethodName, h.Name); lacks {
		return remenv.ComposeUp{}
	}
	which := h.Docker
	if which == "" {
		which = remenv.AnswerAccount
	}
	if !stop {
		up, _ := api.Compose(ctx, dir, which)
		return up
	}
	up, err := api.ComposeStop(ctx, dir, which)
	if err != nil {
		log.Printf("move: docker compose couldn't stop in %s on %s: %v", dir, h.Name, err)
	}
	return up
}
