package windowview

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type listFollow struct {
	key   followRow
	drawn bool
}

const followAfterKey = time.Second

type followRow struct {
	space, row core.ID
	path       string
	kind       byte
}

func (f *listFollow) moved(key followRow, now, keyAt time.Time) bool {
	shown := !f.drawn
	f.drawn = true
	if key == f.key && !shown {
		return false
	}
	changed := key != f.key
	f.key = key
	return shown || changed && now.Sub(keyAt) < followAfterKey
}

func (f *listFollow) again() { f.drawn = false }
