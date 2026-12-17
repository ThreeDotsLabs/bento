//go:build !darwin

package typepace

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

func Watch(fsys files.FS, view uintptr)   {}
func SetAtOnce(on bool)                   {}
func Output()                             {}
func SetQuiet(on bool)                    {}
func FrameStart(now time.Time, to Target) {}
func FrameEnd(now time.Time)              {}
func First() (Typing, bool)               { return Typing{}, false }
