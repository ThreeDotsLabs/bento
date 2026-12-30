package codeview

import (
	"image"
	"sync"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type VideoPlayer interface {
	Play()
	Pause()
	Playing() bool
	Seek(at time.Duration)
	Position() time.Duration
	Length() time.Duration
	Ended() bool
	SetMuted(bool)
	Muted() bool
	Frame() (img *image.RGBA, seq uint64)
	Close()
}

type VideoOpener func(path string) (VideoPlayer, error)

func (u *CodeView) SetVideoOpener(open VideoOpener) { u.MdRef().openVideo = open }

const videoBar = unit.Dp(30)

const videoForget = 600

const videoFrame = 33 * time.Millisecond

type mdVideoState struct {
	file string
	seen int

	mu      sync.Mutex
	p       VideoPlayer
	opening bool
	err     string

	seq   uint64
	op    paint.ImageOp
	shown bool
}

func (m *MdViews) video(id string) *mdVideoState {
	if m.videos == nil {
		m.videos = map[string]*mdVideoState{}
	}
	v, ok := m.videos[id]
	if !ok {
		v = &mdVideoState{}
		m.videos[id] = v
	}
	v.seen = m.frame
	return v
}

func (m *MdViews) sweepVideos() {
	for id, v := range m.videos {
		v.mu.Lock()
		p := v.p
		v.mu.Unlock()
		switch {
		case m.frame-v.seen > videoForget:
			if p != nil {
				p.Close()
			}
			delete(m.videos, id)
		case m.frame-v.seen > 1 && p != nil && p.Playing():
			p.Pause()
		}
	}
}

func (u *CodeView) setVideoFile(id, file string) {
	if file != "" {
		u.MdRef().video(id).file = file
	}
}

func (u *CodeView) mdVideoPlaying(gtx layout.Context, m MdMedia, click bool, at image.Point, size image.Point) layout.Dimensions {
	v := u.MdRef().video(m.ID)
	open := u.MdRef().openVideo
	v.mu.Lock()
	p, opening, failed := v.p, v.opening, v.err
	v.mu.Unlock()
	bar := gtx.Dp(videoBar)
	if p == nil {
		switch {
		case click && !opening && open != nil && v.file != "":
			u.startVideo(gtx, v, open)
			opening = true
		case !opening && failed == "":
			return layout.Dimensions{}
		}
		kit.FillRectAt(gtx, image.Rectangle{Max: size}, videoBlack)
		why := "Opening " + m.Name + "…"
		if failed != "" {
			why = failed
		}
		u.WakeAt(gtx.Now.Add(100 * time.Millisecond))
		return layout.Center.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, videoInk, why).Layout)
	}
	if click {
		u.videoClick(p, at, size, bar)
	}
	if img, seq := p.Frame(); img != nil && (seq != v.seq || !v.shown) {
		v.op, v.seq, v.shown = paint.NewImageOp(img), seq, true
	}
	kit.FillRectAt(gtx, image.Rectangle{Max: size}, videoBlack)
	if v.shown {
		pic := gtx
		pic.Constraints = layout.Exact(image.Pt(size.X, max(size.Y-bar, 0)))
		widget.Image{Src: v.op, Fit: widget.Contain, Position: layout.Center}.Layout(pic)
	}
	if !p.Playing() {
		pic := gtx
		pic.Constraints = layout.Exact(image.Pt(size.X, max(size.Y-bar, 0)))
		u.videoMarks(pic, m.ID, 0)
	} else {
		u.WakeAt(gtx.Now.Add(videoFrame))
	}
	off := op.Offset(image.Pt(0, size.Y-bar)).Push(gtx.Ops)
	u.videoBarDraw(gtx, m.ID, p, image.Pt(size.X, bar))
	off.Pop()
	return layout.Dimensions{Size: size}
}

func (u *CodeView) startVideo(gtx layout.Context, v *mdVideoState, open VideoOpener) {
	v.mu.Lock()
	v.opening, v.err = true, ""
	v.mu.Unlock()
	file := v.file
	crash.Go("opening a video", func() {
		p, err := open(file)
		v.mu.Lock()
		defer v.mu.Unlock()
		v.opening = false
		if err != nil {
			v.err = "Can't play it: " + err.Error()
			return
		}
		v.p = p
		p.Play()
	})
}

func (u *CodeView) videoClick(p VideoPlayer, at, size image.Point, bar int) {
	track, sound := videoBarParts(size.X, bar)
	switch {
	case at.Y >= size.Y-bar && at.X >= track.Min && at.X < track.Max:
		p.Seek(time.Duration(float64(p.Length()) * float64(at.X-track.Min) / float64(max(track.Max-track.Min, 1))))
	case at.Y >= size.Y-bar && at.X >= sound:
		p.SetMuted(!p.Muted())
	case p.Playing():
		p.Pause()
	default:
		p.Play()
	}
}

type span struct{ Min, Max int }

func videoBarParts(w, h int) (track span, sound int) {
	sound = w - 5*h/2
	return span{Min: 4 * h, Max: max(sound-h/2, 4*h)}, sound
}

func (u *CodeView) videoBarDraw(gtx layout.Context, id string, p VideoPlayer, size image.Point) {
	kit.FillRectAt(gtx, image.Rectangle{Max: size}, videoShade)
	track, sound := videoBarParts(size.X, size.Y)
	pad := (size.Y - gtx.Dp(10)) / 2
	off := op.Offset(image.Pt(pad, pad)).Push(gtx.Ops)
	if p.Playing() {
		w := gtx.Dp(3)
		kit.FillRectAt(gtx, image.Rect(0, 0, w, gtx.Dp(10)), videoInk)
		kit.FillRectAt(gtx, image.Rect(2*w, 0, 3*w, gtx.Dp(10)), videoInk)
	} else {
		playMark(gtx, gtx.Dp(10), videoInk)
	}
	off.Pop()
	at, length := p.Position(), p.Length()
	t := gtx
	t.Constraints = layout.Constraints{Max: image.Pt(track.Min-size.Y, size.Y)}
	m := op.Record(gtx.Ops)
	d := u.Area(id+":time", u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, videoInk, clock(at)+" / "+clock(length)).Layout)(t)
	call := m.Stop()
	off = op.Offset(image.Pt(size.Y, (size.Y-d.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
	line := gtx.Dp(3)
	y := (size.Y - line) / 2
	kit.FillRectAt(gtx, image.Rect(track.Min, y, track.Max, y+line), videoTrack)
	if length > 0 {
		x := track.Min + int(float64(track.Max-track.Min)*float64(at)/float64(length))
		kit.FillRectAt(gtx, image.Rect(track.Min, y, x, y+line), videoInk)
	}
	word := "Sound"
	if p.Muted() {
		word = "Muted"
	}
	s := gtx
	s.Constraints = layout.Constraints{Max: image.Pt(size.X-sound, size.Y)}
	m = op.Record(gtx.Ops)
	d = u.Area(id+":sound", u.Label(theme.FontUI, theme.TextSizeSmall, videoInk, word).Layout)(s)
	call = m.Stop()
	off = op.Offset(image.Pt(sound+(size.X-sound-d.Size.X)/2, (size.Y-d.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
}
