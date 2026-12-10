package sandbox

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type VMInfo struct {
	SpaceID                  core.ID
	Name                     string
	Status                   string
	DiskBytes                int64
	DiskSize, Used, FillSize int64
	Busy, Problem            string
	BusySince                time.Time
}

type VMDisk struct {
	Used, Size int64
	Summary    DiskSummary
	HasSummary bool
}

func (d VMDisk) Full() bool { return d.Size > 0 && d.Used*100 >= d.Size*95 }

func (v VMInfo) Running() bool { return v.Status == "Running" }
