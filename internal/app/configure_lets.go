package app

import (
	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

func withLets(ch core.SettingChange, runs core.SandboxType) core.SettingChange {
	if ch.Key == "sandbox.docker" {
		ch.ValueLabel, ch.OldLabel = spacesettings.DockerLabel(ch.ValueLabel, runs), spacesettings.DockerLabel(ch.OldLabel, runs)
	}
	l := appsettings.ChangeLets(ch, runs)
	ch.Lets, ch.LetsShort = l.String(), l.Short(ch.SpaceName)
	return ch
}
