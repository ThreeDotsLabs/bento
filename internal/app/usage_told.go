package app

import (
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/notify"
)

func (a *App) ringUsageTold(now time.Time, ev core.UsageTold) {
	id := "usage-told:" + string(ev.AccountID) + ":" + strconv.Itoa(int(ev.Kind))
	body, _, _ := strings.Cut(ev.Body, "\n")
	a.ring(now, ringing{
		ping:  core.Ping{ID: core.ID(id), Kind: core.PingUsage, Title: ev.Title, What: body},
		sound: notify.Usage, custom: a.State.Settings.SoundUsage,
		toast:   notify.Toast{ID: id, Title: ev.Title, Body: body},
		balloon: true,
	})
}
