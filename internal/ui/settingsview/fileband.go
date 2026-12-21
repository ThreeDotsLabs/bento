package settingsview

import (
	"image"
	"image/color"
	"path/filepath"
	"strconv"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

const FileBandHeight unit.Dp = 30

type fileBandState struct {
	review, later, cardReview widget.Clickable
	lastSpace, cardFor        core.ID
	veil                      int
}

func (u *SettingsView) FileBandWords(sp core.Space, st core.SpaceFileState) string {
	rec := u.State().Sandboxing.Record(sp.Repo())
	with := "Bento's defaults"
	if at := lastAllowed(rec); !at.IsZero() {
		with = "what you allowed " + onDay(u.Now(), at)
	}
	file := "space.yml"
	alsoOff := ""
	if st.Refused > 0 {
		alsoOff = " · " + filePlural(st.Waiting, "setting", "settings") + " to review, " + strconv.Itoa(st.Refused) + " not allowed"
	}
	switch st.Kind {
	case core.FileHasError:
		head := st.Error.Head
		if st.Error.Line > 0 && filepath.Ext(st.Error.Path) != "" && head == filepath.Base(st.Error.Path)+" has an error" {
			head += " on line " + strconv.Itoa(st.Error.Line)
		}
		if st.Error.Good {
			return head + " · new agents use its last working version"
		}
		return head + " · agents won't start until it's fixed"
	case core.FileWaitsNew:
		return file + " needs your review" + alsoOff + " · agents won't start until you do"
	case core.FileWaitsInUse:
		return file + " asks" + alsoOff + " · in use until you answer"
	case core.FileWaitsChanged:
		return file + " changed" + alsoOff + " · new agents start with " + with
	case core.FileNotAllowed:
		return file + ": " + filePlural(st.Refused, "setting", "settings") + " not allowed · agents run with " + with
	}
	return ""
}

func filePlural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func (u *SettingsView) fileCardWords(sp core.Space, st core.SpaceFileState) (title, line string) {
	file := "space.yml"
	waiting := filePlural(st.Waiting, "setting", "settings") + " to review. "
	switch st.Kind {
	case core.FileHasError:
		title = st.Error.Head
		if st.Error.Good {
			return title, "Until it's fixed, new agents use its last working version."
		}
		return title, "Agents won't start until it's fixed."
	case core.FileWaitsNew:
		return file + " needs your review", waiting + "Agents won't start until you review it."
	case core.FileWaitsInUse:
		return file + " asks", waiting + "In use until you answer."
	}
	with := "Bento's defaults"
	if at := lastAllowed(u.State().Sandboxing.Record(sp.Repo())); !at.IsZero() {
		with = "what you allowed " + onDay(u.Now(), at)
	}
	return file + " changed", waiting + "New agents start with " + with + "."
}

func (u *SettingsView) fileBandSpace() (core.Space, bool) {
	id := u.State().ActiveSpaceID
	if id == "" {
		return core.Space{}, false
	}
	return u.State().Space(id)
}

func (u *SettingsView) FileBand(gtx layout.Context) layout.Dimensions {
	sp, ok := u.fileBandSpace()
	if !ok {
		return layout.Dimensions{}
	}
	st := u.State().FileStateOf(sp)
	b := &u.fileBand
	if b.lastSpace != sp.ID {
		b.lastSpace, b.cardFor = sp.ID, ""
		if u.State().FileCardShows(sp) {
			b.cardFor = sp.ID
		}
	}
	if st.Kind == core.FileFine {
		return layout.Dimensions{}
	}
	if b.review.Clicked(gtx) {
		u.reviewFile(sp, st)
	}
	label := "Review…"
	if st.Kind == core.FileHasError {
		label = "Open in Editor"
	}
	ink := windowview.FileInk(st.Kind)
	words := u.FileBandWords(sp, st)
	textInk := theme.Text
	tint := theme.Mix(theme.Bg, ink, 0.12)
	if st.Kind == core.FileNotAllowed {
		textInk, tint = theme.TextDim, theme.Bg
	}
	h := gtx.Dp(FileBandHeight)
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, h)
	gtx.Constraints.Max.Y = h
	return kit.LabelledBox("file-band:"+sp.Name, func(gtx layout.Context) layout.Dimensions {
		kit.FillRectAt(gtx, image.Rect(0, 0, gtx.Constraints.Max.X, h), tint)
		kit.FillRectAt(gtx, image.Rect(0, h-gtx.Dp(1), gtx.Constraints.Max.X, h), theme.Border)
		return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h-gtx.Dp(1), h-gtx.Dp(1)
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return kit.FileMark(gtx, kit.FileMarkSize, ink) }),
					kit.Hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.TextTip(gtx, "file-band-words:"+sp.Name, words, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeSmall, textInk, words)
							l.MaxLines = 1
							return kit.LabelledBox("file-band-text:"+words, l.Layout)(gtx)
						})
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						u.NoTabStop(&b.review)
						return u.ButtonWith(gtx, &b.review, "btn:file-band-review", kit.ButtonPlain, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, label))
					}),
				)
			})
		})
	})(gtx)
}

func (u *SettingsView) reviewFile(sp core.Space, st core.SpaceFileState) {
	if st.Kind == core.FileHasError && st.Error.Path != "" {
		u.OpenInBento(filepath.Join(sp.Path, st.Error.Path), st.Error.Line)
		return
	}
	u.OpenSpaceSettingsOn(sp, uiview.SpaceTabOverview)
}

func (u *SettingsView) FileCard(gtx layout.Context) layout.Dimensions {
	sp, ok := u.fileBandSpace()
	b := &u.fileBand
	if !ok || b.cardFor != sp.ID || !u.State().FileCardShows(sp) {
		return layout.Dimensions{}
	}
	st := u.State().FileStateOf(sp)
	if b.later.Clicked(gtx) {
		u.Sink().Push(core.PutFileAside{SpaceID: sp.ID, Key: st.Key})
		b.cardFor = ""
		return layout.Dimensions{}
	}
	if b.cardReview.Clicked(gtx) {
		u.reviewFile(sp, st)
		b.cardFor = ""
		return layout.Dimensions{}
	}
	title, line := u.fileCardWords(sp, st)
	label := "Review…"
	if st.Kind == core.FileHasError {
		label = "Open in Editor"
	}
	size := gtx.Constraints.Max
	kit.FillRectAt(gtx, image.Rect(0, 0, size.X, size.Y), color.NRGBA{A: 0x66})
	veil := clip.Rect(image.Rect(0, 0, size.X, size.Y)).Push(gtx.Ops)
	event.Op(gtx.Ops, &b.veil)
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &b.veil, Kinds: pointer.Press | pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}}); !ok {
			break
		}
	}
	veil.Pop()
	w := min(gtx.Dp(400), size.X-gtx.Dp(32))
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, size.Y)}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = cgtx.Constraints
		return kit.LabelledBox("file-card:"+sp.Name, func(gtx layout.Context) layout.Dimensions {
			return u.BoxPadded(gtx, theme.BorderLight, theme.Popup, 14, func(gtx layout.Context) layout.Dimensions {
				{
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return kit.FileMark(gtx, kit.FileMarkSize, windowview.FileInk(st.Kind))
								}),
								kit.Hspace(8),
								layout.Flexed(1, kit.LabelledBox("file-card-title:"+title, wrapped(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, title)))),
							)
						}),
						kit.Vspace(4),
						layout.Rigid(kit.LabelledBox("file-card-line:"+line, wrapped(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, line)))),
						kit.Vspace(12),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									u.NoTabStop(&b.later)
									return u.Button(gtx, &b.later, "btn:file-card-later", "Later", false)
								}),
								kit.Hspace(8),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									u.NoTabStop(&b.cardReview)
									return u.Button(gtx, &b.cardReview, "btn:file-card-review", label, true)
								}),
							)
						}),
					)
				}
			})
		})(gtx)
	})
}

func wrapped(l material.LabelStyle) layout.Widget {
	l.MaxLines = 0
	return l.Layout
}
