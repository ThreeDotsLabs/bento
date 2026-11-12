//go:build !darwin

package cursorkeep

import (
	gioapp "gioui.org/app"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

func Keep(fsys files.FS, w *gioapp.Window, view uintptr) {}
