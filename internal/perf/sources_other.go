//go:build !(darwin && cgo)

package perf

import (
	"errors"
	"time"
)

var ErrUnsupported = errors.New("perf: measuring is only implemented on macOS")

const Supported = false

type unsupportedSources struct{}

func NewSources() Sources { return unsupportedSources{} }

func (unsupportedSources) Process(int) (ProcStat, error)      { return ProcStat{}, ErrUnsupported }
func (unsupportedSources) Threads(int) ([]ThreadStat, error)  { return nil, ErrUnsupported }
func (unsupportedSources) Tree(int) ([]ProcStat, error)       { return nil, ErrUnsupported }
func (unsupportedSources) GPU(int) (GPUStat, error)           { return GPUStat{}, nil }
func (unsupportedSources) MachineCPU() (time.Duration, error) { return 0, ErrUnsupported }
