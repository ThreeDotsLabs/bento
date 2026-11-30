package sandbox

import (
	"runtime"
	"sync/atomic"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const MacOnlyWords = "the Mac sandbox is macOS only"

var goos atomic.Value

func OnThisOS(t core.SandboxType) bool {
	return t != core.SandboxMac || currentOS() == "darwin"
}

func KindsOnThisOS() []core.SandboxType {
	out := make([]core.SandboxType, 0, len(core.SandboxTypes))
	for _, t := range core.SandboxTypes {
		if OnThisOS(t) {
			out = append(out, t)
		}
	}
	return out
}

func OSName() string {
	if currentOS() == "darwin" {
		return "macOS"
	}
	return "Linux"
}

func currentOS() string {
	if s, ok := goos.Load().(string); ok {
		return s
	}
	return runtime.GOOS
}

func UseOS(s string) (restore func()) {
	was := currentOS()
	goos.Store(s)
	return func() { goos.Store(was) }
}
