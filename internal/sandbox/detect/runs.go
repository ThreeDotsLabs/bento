package detect

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func (d Detection) Runs(t core.SandboxType, engine string) bool {
	switch t {
	case core.SandboxNone:
		return true
	case core.SandboxVM:
		return d.Lima.Installed
	case core.SandboxMac:
		return d.Mac.Available && sandbox.Implemented(t)
	case core.SandboxDocker:
		_, ok := d.Engine(engine)
		return ok && sandbox.Implemented(t)
	}
	return false
}
