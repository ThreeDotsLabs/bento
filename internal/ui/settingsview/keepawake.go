package settingsview

import (
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
)

var keepAwake = sync.OnceValue(func() int { return core.KeepAwakeFor(perf.TotalMemory()) })
