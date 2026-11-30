//go:build !darwin

package scrollpace

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

func Watch(fsys files.FS, view uintptr) {}
func SetAtOnce(on bool)                 {}
func FrameStart(now time.Time)          {}
func FrameEnd(now time.Time, f Frame)   {}
func Focus(at time.Time, on bool)       {}
func SetBuild(build string)             {}
func SetProbe(probe func() Counters)    {}
