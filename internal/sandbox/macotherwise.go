package sandbox

import (
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	MacNoMountPoints = "the Mac sandbox has no mount points"
	MacNoSecretPaths = "the Mac sandbox has no paths of its own"
	MacNoCacheCopy   = "the Mac sandbox has no copy step: it starts the cache fresh per space"
	MacNoBuiltInside = "the Mac sandbox builds with your Mac's own tools: what they build fits your Mac, so it stays in the worktree"
)

func MacOtherwise(sb core.Sandbox, home string, missing []string) []string {
	if sb.Type != core.SandboxMac {
		return nil
	}
	var out []string
	for _, mt := range sb.Mounts {
		if source, target := mt.Paths(home, home); mt.Target != "" && target != source {
			out = append(out, "Folder "+mt.Source+" at its path on your Mac, not "+mt.Target+": "+MacNoMountPoints)
		}
	}
	for _, sec := range sb.Secrets {
		if sec.Delivery != core.DeliverFile || sec.Group == core.SecretSignIn || sec.Name == "CLAUDE_CODE_OAUTH_TOKEN" || slices.Contains(missing, sec.Name) {
			continue
		}
		out = append(out, "Secret "+sec.Name+" in bento's folder, not "+sec.Path+": "+MacNoSecretPaths+"; $"+sec.Name+" holds where")
	}
	return out
}
