package app

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

func (a *App) atOnceBlocks(ch core.SettingChange) string {
	if ch.Direction != core.DirectionTighter {
		return ""
	}
	if ch.ThisMac() {
		if r, ok := appsettings.Find(ch.Key); ok && r.Help != "" {
			return "Tightens · " + r.Help
		}
		return ""
	}
	v := strings.Trim(strings.TrimSpace(ch.InEffect()), `"'`)
	sp, _ := a.State.Space(ch.SpaceID)
	switch ch.Key {
	case "sandbox.network":
		m, _ := spacefile.NetworkOf(v)
		for _, t := range []core.SandboxType{sp.Sandbox.Type, core.SandboxDocker, core.SandboxVM, core.SandboxMac} {
			for _, w := range sandbox.NetworkWords(t) {
				if w.Mode == m && m != core.NetUnset && w.Wont != "" {
					return "Blocks " + w.Wont
				}
			}
		}
	case "sandbox.runs-in":
		for _, p := range sandbox.Presets {
			if string(p.Type) == v && len(p.Blocks) > 0 {
				return "Blocks " + strings.Join(p.Blocks, ", ")
			}
		}
	}
	if r, ok := spacesettings.Find(ch.Key); ok && r.Help != "" {
		return "Tightens · " + r.Help
	}
	return ""
}
