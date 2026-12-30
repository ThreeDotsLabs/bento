package codeview

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

var (
	videoTrack = color.NRGBA{R: 255, G: 255, B: 255, A: 0x55}
	videoShade = color.NRGBA{R: 20, G: 22, B: 26, A: 0xc0}
	videoInk   = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
)

type PostFileView struct {
	ID, Path, Name string
	WT             core.ID
	Removable      bool
}

func (u *CodeView) PostFile(gtx layout.Context, f PostFileView) (dims layout.Dimensions, remove bool) {
	m := MdMedia{ID: f.ID, Name: f.Name, Alt: f.Name, Removable: f.Removable}
	why := ""
	if u.Pulls() != nil {
		ap, ok := u.Pulls().AttachmentPicture(f.WT, f.Path)
		m.Ok, m.Video, m.Pic, m.Length = ok, ap.Video, ap.Pic.Image, ap.Length
		why = ap.Err
		if ok && ap.Pic.Image == nil {
			m.Err = ap.Pic.Err
			if m.Err == "" {
				m.Err = why
			}
			if m.Err == "" {
				m.Err = "can't be drawn"
			}
			why = ""
		}
		if m.Video {
			if full, ok := u.Pulls().AttachmentPath(f.WT, f.Path); ok {
				u.setVideoFile(m.ID, full)
			}
		}
	}
	var look bool
	dims = layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			var d layout.Dimensions
			d, look, remove = u.mdMediaWidget(gtx, m)
			return d
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if why == "" {
				return layout.Dimensions{}
			}
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, f.Name+": "+why)
			l.MaxLines = 2
			return layout.Inset{Top: 3}.Layout(gtx, u.Area(f.ID+":caption", l.Layout))
		}),
	)
	if look {
		u.openPostFile(f)
	}
	return dims, remove
}

func (u *CodeView) leaveOutButton(gtx layout.Context, id string, hovered bool) layout.Dimensions {
	return kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		d := gtx.Dp(22)
		shade := videoShade
		if hovered {
			shade = theme.Accent
		}
		kit.FillEllipse(gtx, image.Rect(0, 0, d, d), shade)
		inset := (d - gtx.Dp(14)) / 2
		off := op.Offset(image.Pt(inset, inset)).Push(gtx.Ops)
		kit.SmallIconColour(gtx, u.Icons().Close, 14, videoInk)
		off.Pop()
		return layout.Dimensions{Size: image.Pt(d, d)}
	})(gtx)
}

func (t *postFileTap) onX() bool { return t.at.In(t.x) }

func (u *CodeView) PostFileTook(gtx layout.Context, id string) bool {
	t := u.postFileTapOf(id)
	t.read(gtx)
	return t.took
}

type postFileTap struct {
	hover, pressed     bool
	at                 image.Point
	box, x             image.Rectangle
	look, remove, took bool
}

func (u *CodeView) postFileTapOf(id string) *postFileTap {
	if u.MdRef().fileTaps == nil {
		u.MdRef().fileTaps = map[string]*postFileTap{}
	}
	t, ok := u.MdRef().fileTaps[id]
	if !ok {
		t = &postFileTap{}
		u.MdRef().fileTaps[id] = t
	}
	return t
}

func (t *postFileTap) read(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: t, Kinds: pointer.Press | pointer.Release | pointer.Enter | pointer.Leave | pointer.Move | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		pt := image.Pt(int(e.Position.X), int(e.Position.Y))
		switch e.Kind {
		case pointer.Enter, pointer.Move:
			t.hover, t.at = true, pt
		case pointer.Leave:
			t.hover = false
		case pointer.Cancel:
			t.hover, t.pressed = false, false
		case pointer.Press:
			t.pressed, t.at, t.took = true, pt, true
			gtx.Execute(pointer.GrabCmd{Tag: t, ID: e.PointerID})
		case pointer.Release:
			if t.pressed && pt.In(t.box) {
				if pt.In(t.x) {
					t.remove = true
				} else {
					t.look = true
				}
			}
			t.pressed, t.took = false, true
		}
	}
}

func (u *CodeView) videoMarks(gtx layout.Context, id string, length time.Duration) layout.Dimensions {
	size := gtx.Constraints.Min
	d := gtx.Dp(34)
	c := image.Pt(size.X/2, size.Y/2)
	disc := image.Rect(c.X-d/2, c.Y-d/2, c.X+d/2, c.Y+d/2)
	kit.FillEllipse(gtx, disc, videoShade)
	var tri clip.Path
	tri.Begin(gtx.Ops)
	s := float32(d) / 34
	tri.MoveTo(f32.Pt(float32(c.X)-5*s, float32(c.Y)-8*s))
	tri.LineTo(f32.Pt(float32(c.X)+9*s, float32(c.Y)))
	tri.LineTo(f32.Pt(float32(c.X)-5*s, float32(c.Y)+8*s))
	tri.Close()
	paint.FillShape(gtx.Ops, videoInk, clip.Outline{Path: tri.End()}.Op())
	if length > 0 {
		layout.SE.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(theme.PadSmall).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						kit.FillRoundRect(gtx, gtx.Constraints.Min, videoShade, gtx.Dp(3))
						return layout.Dimensions{Size: gtx.Constraints.Min}
					},
					func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 4, Right: 4}.Layout(gtx, u.Area(id+":length", u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, videoInk, clock(length)).Layout))
					},
				)
			})
		})
	}
	return layout.Dimensions{Size: size}
}

func clock(d time.Duration) string {
	s := int(d.Round(time.Second) / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func (u *CodeView) postFileOp(img image.Image) paint.ImageOp {
	if u.MdRef().fileOps == nil || len(u.MdRef().fileOps) > 32 {
		u.MdRef().fileOps = map[image.Image]paint.ImageOp{}
	}
	o, ok := u.MdRef().fileOps[img]
	if !ok {
		o = paint.NewImageOp(img)
		u.MdRef().fileOps[img] = o
	}
	return o
}

func (u *CodeView) openPostFile(f PostFileView) {
	wt := f.WT
	if wt == "" {
		wt = u.State().ActiveWorktreeID
	}
	if wt == "" {
		u.Sink().Push(core.ShowInFinder{Paths: []string{f.Path}})
		return
	}
	u.Sink().Push(core.OpenFile{WorktreeID: wt, Path: f.Path, Pin: true, Scratch: filepath.IsAbs(f.Path)})
}
