//go:build !darwin

package videoplay

import (
	"errors"
	"image"
	"time"
)

type handle uintptr

func open(string) (handle, time.Duration, error) {
	return 0, 0, errors.New("videos play on the Mac only")
}

func (handle) play()                   {}
func (handle) pause()                  {}
func (handle) playing() bool           { return false }
func (handle) seek(time.Duration)      {}
func (handle) position() time.Duration { return 0 }
func (handle) ended() bool             { return false }
func (handle) setMuted(bool)           {}
func (handle) muted() bool             { return false }
func (handle) next() *image.RGBA       { return nil }
func (handle) close()                  {}

func runMainLoop() { select {} }
