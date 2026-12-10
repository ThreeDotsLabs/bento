package docker

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

const labelDisable = "label=disable"

const selinuxFor = time.Minute

const selinuxAsk = 10 * time.Second

type selinuxCache struct {
	mu    sync.Mutex
	known bool
	on    bool
	at    time.Time
}

func selinuxIn(opts []string) bool {
	return slices.ContainsFunc(opts, func(o string) bool {
		name, _, _ := strings.Cut(o, ",")
		return strings.TrimSpace(name) == "name=selinux"
	})
}

func (d *Client) selinuxOn(ctx context.Context) bool {
	d.selinux.mu.Lock()
	known, on, at := d.selinux.known, d.selinux.on, d.selinux.at
	d.selinux.mu.Unlock()
	if known && time.Since(at) < selinuxFor {
		return on
	}
	actx, cancel := context.WithTimeout(ctx, selinuxAsk)
	defer cancel()
	res, err := d.c.Info(actx, client.InfoOptions{})
	if err != nil {
		return false
	}
	on = selinuxIn(res.Info.SecurityOptions)
	d.selinux.mu.Lock()
	d.selinux.known, d.selinux.on, d.selinux.at = true, on, time.Now()
	d.selinux.mu.Unlock()
	return on
}

func (d *Client) create(ctx context.Context, o client.ContainerCreateOptions) (client.ContainerCreateResult, error) {
	if d.selinuxOn(ctx) {
		o.HostConfig = withLabelDisable(o.HostConfig)
	}
	return d.c.ContainerCreate(ctx, o)
}

func withLabelDisable(hc *container.HostConfig) *container.HostConfig {
	out := &container.HostConfig{}
	if hc != nil {
		c := *hc
		out = &c
	}
	if !slices.Contains(out.SecurityOpt, labelDisable) {
		out.SecurityOpt = append(slices.Clone(out.SecurityOpt), labelDisable)
	}
	return out
}
