package uiview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func PresetName(t core.SandboxType) string { return sandbox.PresetOf(t).Name() }
