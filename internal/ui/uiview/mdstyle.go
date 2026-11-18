package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

const (
	MdBodyDefault = 16
	MdBodyLarge   = 18
)

func MdLook(e core.EditorSettings) string {
	switch f := e.MDFace(); f {
	case core.MDFaceBook, core.MDFaceWriter:
		return f
	}
	return core.MDFaceQuiet
}
