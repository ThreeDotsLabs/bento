package computerawake

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/computerawake"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/noio"
)

func New(f files.FS, dir string) computerawake.System {
	noio.Check("computerawake")
	return newMac(iokit{}, time.Now, lidMarkIn(f, dir))
}

func ClearLid(f files.FS, dir string) error {
	return newMac(iokit{}, time.Now, lidMarkIn(f, dir)).giveBack()
}

func HoldIdle(d time.Duration) (drop func(), err error) { return holdIdle(iokit{}, d) }
