package ui

import (
	"image"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type PromptImageSource interface {
	PastePromptPicturesWith(kind core.AgentKind, text string, ask func(core.PictureAsk, func(int)), typeText func(), took func(pictures []string, words, problem string))
	PromptImage(path string) (pic diffimage.Picture, ok bool)
}

func (u *UI) SetPromptImageSource(s PromptImageSource) { u.promptImages = s }

type taskImages struct {
	images   []core.PromptImage
	next     int
	pasteTag int
	pasting  bool
	problem  string
	ask      *core.PictureAsk
	pick     func(int)
	asked    bool
	menu     menus.Menu
	hoverTag int
	at       f32.Point
	over     bool
	ops      map[string]paint.ImageOp
}

func (t *taskImages) reset(images []core.PromptImage) {
	t.images, t.next, t.problem = append([]core.PromptImage(nil), images...), 1, ""
	for _, im := range images {
		t.next = max(t.next, im.N+1)
	}
}

func (t *taskImages) add(path string) core.PromptImage {
	im := core.PromptImage{N: t.next, Path: path}
	t.next++
	t.images = append(t.images, im)
	return im
}

var imageTokenAt = regexp.MustCompile(`\[Image #(\d+)\]`)

type tokenSpan struct {
	from, to int
	image    core.PromptImage
}

func (t *taskImages) tokens(text string) []tokenSpan {
	var out []tokenSpan
	for _, m := range imageTokenAt.FindAllStringSubmatchIndex(text, -1) {
		n, _ := strconv.Atoi(text[m[2]:m[3]])
		for _, im := range t.images {
			if im.N == n {
				from := utf8.RuneCountInString(text[:m[0]])
				out = append(out, tokenSpan{from: from, to: from + utf8.RuneCountInString(text[m[0]:m[1]]), image: im})
				break
			}
		}
	}
	return out
}

func (u *UI) taskPasteKeys(gtx layout.Context, f *taskField) {
	ti := &f.images
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &f.text, Name: "V", Required: keymap.Shortcut()},
			key.Filter{Focus: &f.text, Name: "V", Required: key.ModCtrl},
			key.Filter{Focus: &f.text, Name: key.NameDeleteBackward},
			key.Filter{Focus: &f.text, Name: key.NameDeleteForward},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case "V":
			ti.pasting = true
			gtx.Execute(clipboard.ReadCmd{Tag: &ti.pasteTag})
		case key.NameDeleteBackward:
			f.deleteBeside(-1)
		case key.NameDeleteForward:
			f.deleteBeside(+1)
		}
	}
	for {
		ev, ok := gtx.Event(transfer.TargetFilter{Target: &ti.pasteTag, Type: "application/text"})
		if !ok {
			break
		}
		e, ok := ev.(transfer.DataEvent)
		if !ok || !ti.pasting {
			continue
		}
		ti.pasting = false
		r := e.Open()
		b, err := io.ReadAll(r)
		_ = r.Close()
		text := string(b)
		switch {
		case err != nil:
		case u.promptImages != nil && (text == "" || core.NamesPictures(text)):
			typeText := func() {
				if u.popup.task == f {
					f.text.Insert(text)
				}
			}
			ask := func(a core.PictureAsk, choose func(int)) {
				if u.popup.task == f {
					ti.ask, ti.pick, ti.asked = &a, choose, false
				}
			}
			u.promptImages.PastePromptPicturesWith(f.kind, text, ask, typeText, func(pictures []string, words, problem string) {
				if u.popup.task != f {
					return
				}
				ti.problem = problem
				var toks []string
				for _, p := range pictures {
					toks = append(toks, core.ImageToken(ti.add(p).N))
				}
				if words != "" {
					toks = append(toks, words)
				}
				if len(toks) > 0 {
					f.text.Insert(strings.Join(toks, " "))
				}
			})
		default:
			f.text.Insert(text)
		}
	}
}

func (f *taskField) deleteBeside(dir int) {
	start, end := f.text.Selection()
	if start == end {
		for _, t := range f.images.tokens(f.text.Text()) {
			if dir < 0 && t.to == start || dir > 0 && t.from == start {
				f.text.SetCaret(t.from, t.to)
				f.text.Delete(1)
				return
			}
		}
	}
	f.text.Delete(dir)
}

func (u *UI) promptFont(gtx layout.Context) font.Font {
	st := u.state.Settings
	return uiview.Blended(gtx, theme.MonoFont(st.TerminalFont, st.TerminalWeight, false), u.TerminalFontSize(), theme.Current() == theme.Dark, st.TerminalThickness)
}

func (u *UI) taskWords(gtx layout.Context, f *taskField, words layout.Widget) layout.Dimensions {
	ti := &f.images
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &ti.hoverTag, Kinds: pointer.Move | pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			ti.at, ti.over = e.Position, e.Kind != pointer.Leave && e.Kind != pointer.Cancel
		}
	}
	event.Op(gtx.Ops, &ti.pasteTag)
	dims := words(gtx)
	u.taskPictureAsk(gtx, f)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &ti.hoverTag)
	pass.Pop()
	area.Pop()
	if !ti.over || u.promptImages == nil {
		return dims
	}
	var regions []widget.Region
	for _, t := range ti.tokens(f.text.Text()) {
		regions = f.text.Regions(t.from, t.to, regions[:0])
		for _, r := range regions {
			if !image.Pt(int(ti.at.X), int(ti.at.Y)).In(r.Bounds) {
				continue
			}
			u.taskImagePeek(gtx, ti, t.image, r.Bounds)
			return dims
		}
	}
	return dims
}

const taskImagePeekMaxW, taskImagePeekMaxH = 240, 150

func (u *UI) taskImagePeek(gtx layout.Context, ti *taskImages, im core.PromptImage, under image.Rectangle) {
	pic, ok := u.promptImages.PromptImage(im.Path)
	if !ok {
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	caption := "Image #" + strconv.Itoa(im.N)
	switch {
	case pic.Image != nil:
		b := pic.Image.Bounds()
		caption += " · " + strconv.Itoa(b.Dx()) + " × " + strconv.Itoa(b.Dy())
	case pic.Missing:
		caption += " · the file is gone"
	case pic.Err != "":
		caption += " · can't be shown"
	}
	macro := op.Record(gtx.Ops)
	gtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(taskImagePeekMaxW+16), gtx.Dp(taskImagePeekMaxH+40))}
	kit.LabelledBox("task-image-peek", func(gtx layout.Context) layout.Dimensions {
		return u.Box(gtx, theme.BorderLight, theme.Popup, u.taskImagePicture(ti, im, pic, caption))
	})(gtx)
	call := macro.Stop()
	defer op.Offset(image.Pt(under.Min.X, under.Max.Y+gtx.Dp(4))).Push(gtx.Ops).Pop()
	kit.Defer(gtx, call)
}

func (u *UI) taskImagePicture(ti *taskImages, im core.PromptImage, pic diffimage.Picture, caption string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if pic.Image == nil {
					return layout.Dimensions{}
				}
				if ti.ops == nil || len(ti.ops) > 16 {
					ti.ops = map[string]paint.ImageOp{}
				}
				o, ok := ti.ops[im.Path]
				if !ok {
					o = paint.NewImageOp(pic.Image)
					ti.ops[im.Path] = o
				}
				gtx.Constraints.Max = image.Pt(gtx.Dp(taskImagePeekMaxW), gtx.Dp(taskImagePeekMaxH))
				gtx.Constraints.Min = image.Point{}
				return widget.Image{Src: o, Fit: widget.ScaleDown, Position: layout.W}.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, caption).Layout)
			}),
		)
	}
}

func (u *UI) taskPictureAsk(gtx layout.Context, f *taskField) {
	ti := &f.images
	if ti.ask == nil {
		return
	}
	m := &ti.menu
	m.Numbered, m.Area.AbsolutePosition, m.Width = true, true, taskPictureMenuWidth
	caret := f.text.CaretCoords()
	defer op.Offset(image.Pt(int(caret.X), int(caret.Y))).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(1, 1))
	if !ti.asked {
		ti.asked = true
		m.OpenByKey(gtx, &u.Menus, &f.text)
	}
	ask, pick := *ti.ask, ti.pick
	m.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}, func() []menus.MenuItem { return menus.PictureRows(ask, pick) })
	if !m.Area.Active() {
		gtx.Execute(key.FocusCmd{Tag: &f.text})
		ti.ask, ti.pick = nil, nil
	}
}

const taskPictureMenuWidth unit.Dp = 380
