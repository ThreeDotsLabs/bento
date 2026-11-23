//go:build !(darwin && cgo)

package perf

import (
	"context"
	"time"
)

type Raiser struct{}

func (r *Raiser) Raise() int                          { return 0 }
func (r *Raiser) Raised() int                         { return 0 }
func (r *Raiser) Keep(context.Context, time.Duration) {}
