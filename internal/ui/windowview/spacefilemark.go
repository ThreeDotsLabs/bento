package windowview

import (
	"image/color"
	"path/filepath"
	"strconv"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func FileInk(k core.SpaceFileKind) color.NRGBA {
	switch {
	case k == core.FileHasError:
		return theme.Danger
	case k == core.FileNotAllowed:
		return theme.TextDim
	}
	return theme.Caution
}

func FileMarkTip(sp core.Space, st core.SpaceFileState) string {
	switch st.Kind {
	case core.FileHasError:
		return sp.Name + "'s space.yml has an error · Click to open it"
	case core.FileWaitsNew:
		return sp.Name + "'s space.yml needs your review · Click to review"
	case core.FileWaitsInUse:
		return sp.Name + "'s space.yml asks · Click to review"
	case core.FileWaitsChanged:
		return sp.Name + "'s space.yml changed · Click to review"
	case core.FileNotAllowed:
		return sp.Name + ": " + settingsCount(st.Refused) + " of space.yml not allowed · Click to review"
	}
	return ""
}

func settingsCount(n int) string {
	if n == 1 {
		return "1 setting"
	}
	return strconv.Itoa(n) + " settings"
}

func (u *WindowView) ReviewSpaceFile(sp core.Space) {
	st := u.State().FileStateOf(sp)
	if st.Kind == core.FileHasError && st.Error.Path != "" {
		u.OpenInBento(filepath.Join(sp.Path, st.Error.Path), st.Error.Line)
		return
	}
	u.OpenSpaceSettingsOn(sp, uiview.SpaceTabOverview)
}

func (u *WindowView) spaceFileMark(st *RowState, sp core.Space) layout.Widget {
	fs := u.State().FileStateOf(sp)
	if fs.Kind == core.FileFine {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		if st.fileMark.Click.Clicked(gtx) {
			u.ReviewSpaceFile(sp)
		}
		id := "space-file:" + sp.Name
		return u.TextTip(gtx, "space-file-tip:"+sp.Name, FileMarkTip(sp, fs), func(gtx layout.Context) layout.Dimensions {
			return u.RowMark(gtx, &st.fileMark.Click, &st.fileMark.Tip, id, func(gtx layout.Context) layout.Dimensions {
				return kit.LabelledBox("file-mark:"+sp.Name+":"+fileKindName(fs.Kind), func(gtx layout.Context) layout.Dimensions {
					return kit.FileMark(gtx, kit.FileMarkSize, u.MarkInk(FileInk(fs.Kind)))
				})(gtx)
			})
		})
	}
}

func fileKindName(k core.SpaceFileKind) string {
	switch k {
	case core.FileHasError:
		return "error"
	case core.FileWaitsNew, core.FileWaitsInUse, core.FileWaitsChanged:
		return "waits"
	case core.FileNotAllowed:
		return "not-allowed"
	}
	return ""
}
