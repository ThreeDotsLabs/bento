package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/compose"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

type composeDocker interface {
	List(ctx context.Context) ([]compose.Container, error)
	Run(ctx context.Context, dir string, args []string, onLine func(string)) error
	ShellLine(args []string) string
}

var (
	_ composeDocker = macComposeDocker{}
	_ composeDocker = remEnvComposeDocker{}
)

func (a *App) composeDockerOf(root string, environ func() []string) composeDocker {
	pl := termPlaceOf(root)
	if pl.remEnv == "" {
		return macComposeDocker{d: a.Docker, environ: environ}
	}
	h, _ := a.State.RemEnv(pl.remEnv)
	which := h.Docker
	if which == "" {
		which = remenv.AnswerAccount
	}
	return remEnvComposeDocker{place: pl, name: h.Name, which: which, caps: a.remEnvsState().caps[h.ID], api: func() (remenv.API, func(), error) {
		if h.ID == "" {
			return nil, nil, fmt.Errorf("%s is in a remote environment no longer in bento", root)
		}
		return a.remEnvAPI(h)
	}}
}

type macComposeDocker struct {
	d       compose.Docker
	environ func() []string
}

func (m macComposeDocker) docker() compose.Docker {
	d := m.d
	if m.environ != nil {
		if env := m.environ(); env != nil {
			d.Environ = env
		}
	}
	return d
}

func (m macComposeDocker) List(ctx context.Context) ([]compose.Container, error) {
	return m.docker().List(ctx)
}

func (m macComposeDocker) Run(ctx context.Context, dir string, args []string, onLine func(string)) error {
	return m.docker().Run(ctx, dir, args, onLine)
}

func (m macComposeDocker) ShellLine(args []string) string { return m.d.ShellLine(args) }

type remEnvComposeDocker struct {
	place termPlace
	name  string
	which remenv.DockerAnswer
	caps  []string
	api   func() (remenv.API, func(), error)
}

func (d remEnvComposeDocker) lacks(ctx context.Context, api remenv.API, method string) error {
	caps, err := remEnvCapsNow(ctx, d.caps, api)
	if err != nil {
		return err
	}
	if why, lacks := remenvapi.Lacks(caps, method, d.name); lacks {
		return fmt.Errorf("Compose there %s: %s", why, core.UpdateRemEnvWay(d.name))
	}
	return nil
}

func (d remEnvComposeDocker) List(ctx context.Context) ([]compose.Container, error) {
	api, release, err := d.api()
	if err != nil {
		return nil, err
	}
	defer release()
	if err := d.lacks(ctx, api, remenvv1.RemEnv_ComposeList_FullMethodName); err != nil {
		return nil, err
	}
	cs, err := api.ComposeList(ctx, d.which)
	if err != nil {
		return nil, errors.New(remenv.Line(err.Error(), 200))
	}
	out := make([]compose.Container, 0, len(cs))
	for _, c := range cs {
		files := make([]string, 0, len(c.ConfigFiles))
		for _, f := range c.ConfigFiles {
			files = append(files, remenv.RemEnvPath(string(d.place.remEnv), f))
		}
		out = append(out, compose.Container{ID: c.ID, Name: c.Name, Service: c.Service, Project: c.Project, State: compose.State(c.State), Health: compose.Health(c.Health),
			ExitCode: c.ExitCode, Status: c.Status, Ports: c.Ports, Image: c.Image, ConfigFiles: files})
	}
	return out, nil
}

func (d remEnvComposeDocker) Run(ctx context.Context, dir string, args []string, onLine func(string)) error {
	api, release, err := d.api()
	if err != nil {
		return err
	}
	defer release()
	if err := d.lacks(ctx, api, remenvv1.RemEnv_ComposeRun_FullMethodName); err != nil {
		return err
	}
	return api.ComposeRun(ctx, d.place.own(dir), d.own(args), d.which, onLine)
}

func (d remEnvComposeDocker) ShellLine(args []string) string {
	line := compose.Docker{Path: "docker"}.ShellLine(d.own(args))
	if d.which != remenv.AnswerAccount {
		return line
	}
	return `DOCKER_HOST="unix://${XDG_RUNTIME_DIR:-/run/user/$(id -u)}/docker.sock" PATH="$HOME/` + remenv.DockerBin + `:$PATH" ` + line
}

func (d remEnvComposeDocker) own(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = d.place.own(a)
	}
	return out
}
