package codeview

import (
	"image"
	"image/color"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const mdMediaLoadingHeight = unit.Dp(200)

const mdVideoMaxHeight = unit.Dp(640)

const mdMediaGap = unit.Dp(4)

type MdMedia struct {
	ID        string
	Name, Alt string
	Pic       image.Image
	Ok        bool
	Err       string
	Video     bool
	Length    time.Duration
	Want      image.Point
	Removable bool
}

func (u *CodeView) mdMediaWidget(gtx layout.Context, m MdMedia) (dims layout.Dimensions, look, remove bool) {
	tap := u.postFileTapOf(m.ID)
	tap.read(gtx)
	look, remove = tap.look && !m.Video, tap.remove && m.Removable
	play := tap.look && m.Video
	tap.look, tap.remove, tap.took = false, false, false
	if !m.Ok {
		u.WakeAt(gtx.Now.Add(100 * time.Millisecond))
	}
	if m.Video {
		return u.mdVideo(gtx, m, tap, play), false, remove
	}
	size, why := u.mdMediaSize(gtx, m)
	dims = layout.Stack{}.Layout(gtx,
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(size)
			return kit.LabelledBox(m.ID, func(gtx layout.Context) layout.Dimensions {
				if why != "" {
					return u.mdMediaBox(gtx, why, m.Err != "")
				}
				return widget.Image{Src: u.postFileOp(m.Pic), Fit: widget.Fill, Position: layout.NW}.Layout(gtx)
			})(gtx)
		}),
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return u.mdMediaTap(gtx, m, tap, size)
		}),
	)
	return dims, look, remove
}

func (u *CodeView) mdMediaSize(gtx layout.Context, m MdMedia) (image.Point, string) {
	maxW := gtx.Constraints.Max.X
	natural := image.Point{}
	if m.Pic != nil {
		natural = m.Pic.Bounds().Size()
	}
	w, h := m.Want.X, m.Want.Y
	switch {
	case w > 0 && h == 0 && natural.X > 0:
		h = w * natural.Y / natural.X
	case h > 0 && w == 0 && natural.Y > 0:
		w = h * natural.X / natural.Y
	case w == 0 && h == 0:
		w, h = natural.X, natural.Y
	}
	why := ""
	switch {
	case !m.Ok:
		why = "Loading " + m.Name + "…"
	case m.Err != "":
		why = m.Err
	case m.Pic == nil:
		why = "Can't be drawn"
	case natural.X*natural.Y > mdImageMaxPixels:
		why = "Too large to show inline: click to open it"
	}
	if why != "" {
		if m.Alt != "" && m.Ok {
			why = m.Alt + " · " + why
		}
		size := image.Pt(maxW, gtx.Dp(mdMediaLoadingHeight))
		if w > 0 && h > 0 && !m.Ok {
			size = fitWidth(image.Pt(gtx.Dp(unit.Dp(w)), gtx.Dp(unit.Dp(h))), maxW)
		}
		if m.Ok {
			size.Y = 0
		}
		return size, why
	}
	return fitWidth(image.Pt(gtx.Dp(unit.Dp(w)), gtx.Dp(unit.Dp(h))), maxW), ""
}

func fitWidth(s image.Point, maxW int) image.Point {
	if s.X > maxW && s.X > 0 {
		s = image.Pt(maxW, s.Y*maxW/s.X)
	}
	return s
}

func (u *CodeView) mdMediaBox(gtx layout.Context, why string, failed bool) layout.Dimensions {
	size := gtx.Constraints.Min
	ink := theme.TextDim
	if failed {
		ink = theme.Danger
	}
	gtx.Constraints.Min.Y = 0
	m := op.Record(gtx.Ops)
	d := layout.UniformInset(theme.Pad).Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, ink, why).Layout)
	call := m.Stop()
	size.Y = max(size.Y, d.Size.Y)
	r := gtx.Dp(theme.Radius)
	kit.FillRoundRect(gtx, size, theme.Surface, r)
	call.Add(gtx.Ops)
	u.Strokes.Rrect(gtx, image.Rectangle{Max: size}, r, 1, theme.BorderLight)
	return layout.Dimensions{Size: size}
}

func (u *CodeView) mdMediaTap(gtx layout.Context, m MdMedia, tap *postFileTap, size image.Point) layout.Dimensions {
	if tap.hover && !tap.onX() && m.Pic != nil {
		u.Strokes.Rrect(gtx, image.Rectangle{Max: size}, 0, 1, theme.Accent)
	}
	tap.x = image.Rectangle{}
	if m.Removable {
		pad, d := gtx.Dp(theme.PadSmall), gtx.Dp(22)
		tap.x = image.Rect(size.X-pad-d, pad, size.X-pad, pad+d)
		off := op.Offset(tap.x.Min).Push(gtx.Ops)
		u.Tipped(gtx, "tooltip:"+m.ID+":remove", "Leave It Out", func(gtx layout.Context) layout.Dimensions {
			return u.leaveOutButton(gtx, m.ID+":remove", tap.hover && tap.onX())
		})
		off.Pop()
	}
	tap.box = image.Rectangle{Max: size}
	defer clip.Rect(tap.box).Push(gtx.Ops).Pop()
	if m.Pic != nil {
		pointer.CursorPointer.Add(gtx.Ops)
	}
	event.Op(gtx.Ops, tap)
	return layout.Dimensions{Size: size}
}

func (u *CodeView) mdVideo(gtx layout.Context, m MdMedia, tap *postFileTap, play bool) layout.Dimensions {
	maxW := gtx.Constraints.Max.X
	r := gtx.Dp(theme.Radius)
	m2 := op.Record(gtx.Ops)
	d := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = maxW
			return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return playMark(gtx, gtx.Dp(10), theme.TextDim)
					}),
					layout.Rigid(layout.Spacer{Width: theme.PadSmall}.Layout),
					layout.Flexed(1, u.Area(m.ID+":name", u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, m.Name).Layout)),
				)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.Hline(theme.BorderLight)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.mdVideoBody(gtx, m, tap, play, maxW)
		}),
	)
	call := m2.Stop()
	kit.FillRoundRect(gtx, d.Size, theme.Surface, r)
	call.Add(gtx.Ops)
	u.Strokes.Rrect(gtx, image.Rectangle{Max: d.Size}, r, 1, theme.BorderLight)
	return d
}

func (u *CodeView) mdVideoBody(gtx layout.Context, m MdMedia, tap *postFileTap, play bool, maxW int) layout.Dimensions {
	size := image.Pt(maxW, gtx.Dp(mdMediaLoadingHeight))
	if m.Pic != nil {
		n := m.Pic.Bounds().Size()
		size = image.Pt(maxW, maxW*n.Y/max(n.X, 1))
		if limit := gtx.Dp(mdVideoMaxHeight); size.Y > limit {
			size.Y = limit
		}
	}
	return layout.Stack{}.Layout(gtx,
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(size)
			return kit.LabelledBox(m.ID, func(gtx layout.Context) layout.Dimensions {
				if v := u.mdVideoPlaying(gtx, m, play, tap.at, size); v.Size != (image.Point{}) {
					return v
				}
				kit.FillRectAt(gtx, image.Rectangle{Max: size}, videoBlack)
				switch {
				case m.Pic != nil:
					widget.Image{Src: u.postFileOp(m.Pic), Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
					return u.videoMarks(gtx, m.ID, m.Length)
				case !m.Ok:
					return layout.Center.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, videoInk, "Loading "+m.Name+"…").Layout)
				}
				why := m.Err
				if why == "" {
					why = "Can't be played"
				}
				return layout.Center.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, videoInk, why).Layout)
			})(gtx)
		}),
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return u.mdMediaTap(gtx, m, tap, size)
		}),
	)
}

func (u *CodeView) mdPictures(gtx layout.Context, id string, parts []mdPart, text func(gtx layout.Context, in []markdown.Inline) layout.Dimensions) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(parts))
	for i, p := range parts {
		if i > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Height: mdMediaGap}.Layout))
		}
		if p.media == nil {
			in := p.text
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return text(gtx, in) }))
			continue
		}
		ws := make([]layout.Widget, len(p.media))
		for j, w := range p.media {
			ws[j] = w
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return flowMedia(gtx, ws)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func flowMedia(gtx layout.Context, ws []layout.Widget) layout.Dimensions {
	if len(ws) == 1 {
		gtx.Constraints.Min = image.Point{}
		return ws[0](gtx)
	}
	return flowRow(gtx, gtx.Dp(mdMediaGap), ws)
}

func flowRow(gtx layout.Context, gap int, ws []layout.Widget) layout.Dimensions {
	maxW := gtx.Constraints.Max.X
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	x, y, rowH, width := 0, 0, 0, 0
	for _, w := range ws {
		m := op.Record(gtx.Ops)
		d := w(cgtx)
		call := m.Stop()
		if x > 0 && x+d.Size.X > maxW {
			x, y, rowH = 0, y+rowH+gap, 0
		}
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
		rowH, width = max(rowH, d.Size.Y), max(width, x+d.Size.X)
		x += d.Size.X + gap
	}
	return layout.Dimensions{Size: image.Pt(width, y+rowH)}
}

type mdPart struct {
	text  []markdown.Inline
	media []layout.Widget
}

func splitMedia(in []markdown.Inline, draw func(markdown.Inline) layout.Widget) []mdPart {
	var parts []mdPart
	for _, il := range in {
		var w layout.Widget
		if il.Image {
			w = draw(il)
		}
		n := len(parts)
		switch {
		case w != nil && n > 0 && parts[n-1].media != nil:
			parts[n-1].media = append(parts[n-1].media, w)
		case w != nil:
			parts = append(parts, mdPart{media: []layout.Widget{w}})
		case n > 0 && parts[n-1].media == nil:
			parts[n-1].text = append(parts[n-1].text, il)
		default:
			parts = append(parts, mdPart{text: []markdown.Inline{il}})
		}
	}
	out := parts[:0]
	for _, p := range parts {
		n := len(out)
		switch {
		case p.media == nil && blankInlines(p.text):
		case p.media != nil && n > 0 && out[n-1].media != nil:
			out[n-1].media = append(out[n-1].media, p.media...)
		default:
			out = append(out, p)
		}
	}
	return out
}

func blankInlines(in []markdown.Inline) bool {
	for _, il := range in {
		if strings.TrimSpace(il.Text) != "" {
			return false
		}
	}
	return true
}

func mdHasMedia(in []markdown.Inline) bool {
	for _, il := range in {
		if il.Image {
			return true
		}
	}
	return false
}

func (u *CodeView) remoteMedia(id string, il markdown.Inline) layout.Widget {
	link := il.Link
	if u.RemoteImages == nil || !strings.HasPrefix(link, "https://") {
		return nil
	}
	if !gitHubUploadLink(link) && u.State().Settings.Editor.MarkdownNoRemoteImages {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		ap, file, ok := u.RemoteImages.RemoteMedia(link)
		name := linkName(link)
		if file != "" {
			name = filepath.Base(file)
		}
		err := ap.Pic.Err
		if ap.Video {
			err = ""
			if ap.Pic.Image == nil {
				err = ap.Pic.Err
			}
		}
		m := MdMedia{ID: "md-picture:" + id + ":" + link, Name: name, Alt: il.Alt, Pic: ap.Pic.Image, Ok: ok, Err: err,
			Video: ap.Video, Length: ap.Length, Want: image.Pt(il.Width, il.Height)}
		if m.Video && m.Name == "" {
			m.Name = il.Alt
		}
		u.setVideoFile(m.ID, file)
		d, look, _ := u.mdMediaWidget(gtx, m)
		if look && file != "" {
			u.Sink().Push(core.OpenFile{WorktreeID: u.State().ActiveWorktreeID, Path: file, Scratch: true, Pin: true})
		}
		return d
	}
}

func gitHubUploadLink(link string) bool {
	return strings.HasPrefix(link, "https://github.com/user-attachments/assets/") ||
		(strings.HasPrefix(link, "https://github.com/") && strings.Count(link, "/") >= 6 && strings.Contains(link, "/assets/"))
}

func linkName(link string) string {
	if i := strings.IndexAny(link, "?#"); i >= 0 {
		link = link[:i]
	}
	return path.Base(link)
}

var videoBlack = color.NRGBA{A: 0xff}

func playMark(gtx layout.Context, side int, c color.NRGBA) layout.Dimensions {
	var tri clip.Path
	tri.Begin(gtx.Ops)
	s := float32(side)
	tri.MoveTo(f32.Pt(0, 0))
	tri.LineTo(f32.Pt(s*0.85, s/2))
	tri.LineTo(f32.Pt(0, s))
	tri.Close()
	paint.FillShape(gtx.Ops, c, clip.Outline{Path: tri.End()}.Op())
	return layout.Dimensions{Size: image.Pt(side, side)}
}

func (u *CodeView) mdCommentMedia(gtx layout.Context, id string, b markdown.Block, st *MdStyle, colour color.NRGBA, open func(string)) layout.Widget {
	if u.MdRef().style != nil {
		return nil
	}
	text := func(gtx layout.Context, in []markdown.Inline) layout.Dimensions {
		return u.mdText(gtx, id, in, u.BodyRun(gtx, st, colour), open)
	}
	if link, ok := videoLink(b.Inlines); ok && u.RemoteImages != nil {
		return func(gtx layout.Context) layout.Dimensions {
			if ap, _, ok := u.RemoteImages.RemoteMedia(link); !ok || !ap.Video {
				return text(gtx, b.Inlines)
			}
			return u.remoteMedia(id, markdown.Inline{Link: link, Image: true})(gtx)
		}
	}
	if !mdHasMedia(b.Inlines) {
		return nil
	}
	parts := splitMedia(b.Inlines, func(il markdown.Inline) layout.Widget { return u.remoteMedia(id, il) })
	pictures := false
	for _, p := range parts {
		pictures = pictures || p.media != nil
	}
	if !pictures {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions { return u.mdPictures(gtx, id, parts, text) }
}

func videoLink(in []markdown.Inline) (string, bool) {
	link := ""
	for _, il := range in {
		switch {
		case strings.TrimSpace(il.Text) == "" && il.Link == "":
		case il.Link != "" && link == "" && !il.Image && strings.TrimSpace(il.Text) == il.Link:
			link = il.Link
		default:
			return "", false
		}
	}
	return link, link != "" && gitHubUploadLink(link)
}

const (
	mdCellPictureLeast = unit.Dp(48)
	mdCellPictureWant  = unit.Dp(480)
)

func (u *CodeView) mdCellMedia(id string, in []markdown.Inline, run MdSetting, open func(string)) layout.Widget {
	if !u.cellPictures(in) {
		return nil
	}
	text := func(gtx layout.Context, in []markdown.Inline) layout.Dimensions {
		return u.mdText(gtx, id, in, run, open)
	}
	if f := u.MdRef().files; f != nil {
		words, files := splitFiles(in)
		var draw layout.Widget
		if len(words) > 0 {
			draw = func(gtx layout.Context) layout.Dimensions { return text(gtx, words) }
		}
		files = slices.DeleteFunc(files, func(p string) bool { return !slices.Contains(f.Paths, p) })
		if len(files) > 0 {
			return func(gtx layout.Context) layout.Dimensions { return u.mdPostFiles(gtx, draw, *f, files) }
		}
	}
	parts := splitMedia(in, func(il markdown.Inline) layout.Widget { return u.remoteMedia(id, il) })
	return func(gtx layout.Context) layout.Dimensions { return u.mdPictures(gtx, id, parts, text) }
}

func (u *CodeView) cellPictures(in []markdown.Inline) bool {
	if f := u.MdRef().files; f != nil {
		if _, files := splitFiles(in); slices.ContainsFunc(files, func(p string) bool { return slices.Contains(f.Paths, p) }) {
			return true
		}
	}
	if u.MdRef().style != nil {
		return false
	}
	for _, il := range in {
		if il.Image && u.remoteMedia("", il) != nil {
			return true
		}
	}
	return false
}

func cellWords(in []markdown.Inline) []markdown.Inline {
	var out []markdown.Inline
	for _, il := range in {
		if il.Image {
			continue
		}
		if t := strings.TrimSpace(il.Text); strings.HasPrefix(t, postFileLink) && !strings.ContainsAny(t, " \t") {
			continue
		}
		out = append(out, il)
	}
	return out
}
