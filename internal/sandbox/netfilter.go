package sandbox

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type NetFilterReport struct {
	At              time.Time
	Fault           *core.NetFault
	Checking, Again bool
}

func NeedsNetFilter(sb core.Sandbox) bool {
	return sb.Type.Containers() && KeepsOut(sb)
}
