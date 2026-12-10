package codeview

import (
	"image"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

type linkStop struct {
	tag  byte
	span int
}

func (s *ProseState) linkKeys(gtx layout.Context, l *ProseLayout, follow func(string)) []*linkStop {
	n := 0
	for _, ln := range l.Lines {
		for _, f := range ln.Frags {
			if l.spans[f.Span].Link == "" || n > 0 && s.links[n-1].span == f.Span {
				continue
			}
			if n == len(s.links) {
				s.links = append(s.links, &linkStop{})
			}
			s.links[n].span = f.Span
			n++
		}
	}
	stops := s.links[:n]
	for _, st := range stops {
		for {
			ev, ok := gtx.Event(
				key.FocusFilter{Target: &st.tag},
				key.Filter{Focus: &st.tag, Name: key.NameReturn},
				key.Filter{Focus: &st.tag, Name: key.NameEnter},
			)
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press && !e.Repeat {
				follow(l.spans[st.span].Link)
			}
		}
	}
	return stops
}

func (u *CodeView) followLink(link string, open func(string)) {
	switch {
	case link == "" || open == nil:
	case strings.HasPrefix(link, mdPathLink):
		u.OpenDocPath(strings.TrimPrefix(link, mdPathLink))
		u.MdRef().followed = u.MdRef().frame
	default:
		open(link)
		u.MdRef().followed = u.MdRef().frame
	}
}

func (u *CodeView) drawLinkStops(gtx layout.Context, l *ProseLayout, stops []*linkStop) {
	for _, st := range stops {
		rects := l.spanRects(st.span)
		if len(rects) == 0 {
			continue
		}
		c := clip.Rect(rects[0]).Push(gtx.Ops)
		p := pointer.PassOp{}.Push(gtx.Ops)
		event.Op(gtx.Ops, &st.tag)
		p.Pop()
		c.Pop()
		if gtx.Source.Focused(&st.tag) {
			for _, rc := range rects {
				u.Ring(gtx, &st.tag, rc, kit.ButtonRadius(gtx)/2)
			}
		}
	}
}

func (l *ProseLayout) spanRects(i int) []image.Rectangle {
	var out []image.Rectangle
	for _, ln := range l.Lines {
		for _, f := range ln.Frags {
			if f.Span == i {
				out = append(out, image.Rect(f.X, ln.Y, f.X+f.Width, ln.Y+ln.Height))
			}
		}
	}
	return out
}
