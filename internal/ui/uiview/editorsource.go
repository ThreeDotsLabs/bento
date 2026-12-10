package uiview

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type EditorSource interface {
	ReadFile(wt core.ID, path string) (text, version string, state core.FileState, errMsg string)
	WatchFile(wt core.ID, path string)
	UnwatchFile(wt core.ID, path string)
	SaveFile(wt core.ID, path, text string)
	SaveState(wt core.ID, path string) (saving bool, errMsg string, at time.Time)
	FileList(wt core.ID) (paths []string, version uint64, ok bool)
	Untracked(wt core.ID, path string) bool
	HeadText(wt core.ID, path string) (text string, ok bool)
}

type LanguageSource interface {
	SpaceLanguages(wt core.ID) (order []string, ok bool)
}

type IgnoredSource interface {
	IgnoredFiles(wt core.ID) []string
	LoadIgnoredDir(wt core.ID, dir string)
}
