package uiview

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

const HostKindUndoFor = 10 * time.Second

func HostKindSaid(host string, kind core.ForgeKind) string {
	switch kind {
	case core.ForgeGitLab:
		return host + " is read as GitLab"
	case core.ForgeOther:
		return host + " is marked as not supported"
	}
	return host + " is no longer set: Bento detects it"
}

func GitLabLets(host string) string {
	return UpperFirst(appsettings.LetsOf(appsettings.CodeHostKindKey(host), "", string(core.ForgeGitLab), spacesettings.Looser).String()) + "."
}
