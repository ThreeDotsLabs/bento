package uiview

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func ShortDuration(d time.Duration) string { return core.ShortDuration(d) }
