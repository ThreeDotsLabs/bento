package app

import (
	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func withLets(ch core.SettingChange, runs core.SandboxType) core.SettingChange {
	l := appsettings.ChangeLets(ch, runs)
	ch.Lets, ch.LetsShort = l.String(), l.Short(ch.SpaceName)
	return ch
}
