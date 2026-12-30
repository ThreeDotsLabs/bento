package computerawake

import (
	"errors"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/computerawake"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/noio"
)

func New(files.FS, string) computerawake.System {
	noio.Check("computerawake")
	return newFed(ownProgram)
}

func ClearLid(files.FS, string) error { return nil }

func HoldIdle(time.Duration) (drop func(), err error) {
	return nil, errors.New("held by the daemon on macOS only")
}
