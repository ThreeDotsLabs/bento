package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/perf"
)

func (u *UI) Perf() *perf.Sampler { return u.perf }
