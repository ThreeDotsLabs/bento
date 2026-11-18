package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

func Resumable(ag core.Agent) bool { return ag.Status == core.Interrupted && !ag.Resuming }
