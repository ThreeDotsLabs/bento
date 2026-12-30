package findview

import (
	"fmt"
	"image"
	"image/color"
	"path"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/alecthomas/chroma/v2"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/search/grep"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const previewLineHeight unit.Dp = 20

const previewHeadHeight unit.Dp = 26

type previewState struct {
	cut        previewCut
	hit        string
	off        int
	rest       float32
	wheel      byte
	bar        widget.Scrollbar
	barRest    float32
	from, rows int
	total      int
	lexed      string
	lexer      chroma.Lexer
	lines      map[string][]highlight.Span
}

type previewCut struct {
	text    string
	from    int
	n       int
	window  []string
	counted string
	total   int
}

func (c *previewCut) lines(text string, from, n int) (window []string, total int) {
	c.count(text)
	if c.window != nil && c.from == from && c.n == n && c.text == text {
		return c.window, c.total
	}
	window = []string{}
	rest, there := text, true
	for range from - 1 {
		i := strings.IndexByte(rest, '\n')
		if i < 0 {
			there = false
			break
		}
		rest = rest[i+1:]
	}
	for k := 0; there && k < n; k++ {
		l, more, found := strings.Cut(rest, "\n")
		window = append(window, l)
		rest, there = more, found
	}
	c.text, c.from, c.n, c.window = text, from, n, window
	return window, c.total
}

func (c *previewCut) count(text string) int {
	if c.counted != text || c.total == 0 {
		c.counted, c.total = text, strings.Count(text, "\n")+1
	}
	return c.total
}

func previewFirst(line, n, off, total int) int {
	first := line - (n-1)/2 + off
	return max(1, min(first, total-n+1))
}

func (u *FindView) layoutPreview(gtx layout.Context, s *Search, p *previewState, m grep.Match) layout.Dimensions {
	size := gtx.Constraints.Max
	if u.EditorSrc() == nil {
		return layout.Dimensions{Size: size}
	}
	file, wt := m.Path, core.ID(m.Worktree)
	key := fmt.Sprintf("%s\x00%s\x00%d", m.Worktree, m.Path, m.Line)
	if key != p.hit {
		p.hit, p.off, p.rest = key, 0, 0
	}
	text, _, state, _ := u.EditorSrc().ReadFile(wt, file)
	if overlay := u.FindOverlay(wt); overlay[file] != "" {
		text, state = overlay[file], core.FileReady
	}
	lineH := gtx.Dp(previewLineHeight)
	head := gtx.Dp(previewHeadHeight)
	body := image.Rect(0, head, size.X, size.Y)
	p.rows = max((body.Dy()-gtx.Dp(4))/max(lineH, 1), 1)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &p.wheel, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Scroll {
			p.rest += e.Scroll.Y / float32(lineH)
			n := int(p.rest)
			p.rest -= float32(n)
			p.off += n
		}
	}
	track := image.Rect(size.X-gtx.Dp(14), body.Min.Y, size.X-gtx.Dp(4), body.Max.Y)
	if p.total > p.rows {
		start, end := p.viewport()
		if d := uiview.ScrollbarDelta(gtx, &p.bar, layout.Vertical, track, start, end); d != 0 {
			if p.bar.Dragging() {
				p.barRest += d * float32(p.total)
				n := int(p.barRest)
				p.barRest -= float32(n)
				p.off += n
			} else if d > 0 {
				p.off += p.rows - 1
			} else {
				p.off -= p.rows - 1
			}
		}
	}
	headAt := op.Offset(image.Pt(0, 0)).Push(gtx.Ops)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(size.X, head))
	layout.Inset{Left: 14, Right: 14}.Layout(g, func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			var folder layout.Widget
			if dir := path.Dir(file); dir != "." {
				folder = u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, dir).Layout
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return kit.ListWords(gtx, kit.LabelledBox("find-in-files:preview:"+path.Base(file), u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, path.Base(file)).Layout), folder)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !s.several() {
						return layout.Dimensions{}
					}
					return u.worktreeTag(gtx, "find-in-files:preview-worktree", u.name(m.Worktree))
				}),
			)
		})
	})
	headAt.Pop()
	if state != core.FileReady {
		at := op.Offset(body.Min).Push(gtx.Ops)
		layout.Inset{Left: 14, Top: 4}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Reading the file…").Layout)
		at.Pop()
		return layout.Dimensions{Size: size}
	}
	p.total = p.cut.count(text)
	first := previewFirst(m.Line, p.rows, p.off, p.total)
	p.off = first - previewFirst(m.Line, p.rows, 0, p.total)
	window, total := p.cut.lines(text, first, p.rows)
	p.from, p.total = first, total
	st := clip.Rect(body).Push(gtx.Ops)
	event.Op(gtx.Ops, &p.wheel)
	for i, line := range window {
		n, line := first+i, line
		at := op.Offset(image.Pt(0, body.Min.Y+i*lineH)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(size.X, lineH))
		bg := theme.Bg
		if n == m.Line {
			bg = theme.Hover
		}
		kit.Hbar(g, previewLineHeight, bg, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 24}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(40)
						return u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextFaint, fmt.Sprint(n)).Layout(gtx)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if n == m.Line {
							return u.matchLine(gtx, grep.Match{Text: line, Spans: m.Spans})
						}
						return u.codeLine(gtx, p, file, line)
					}),
				)
			})
		})
		at.Pop()
	}
	st.Pop()
	if p.total > p.rows {
		start, end := p.viewport()
		uiview.LayoutScrollbar(gtx, &p.bar, layout.Vertical, track, start, end)
	}
	return layout.Dimensions{Size: size}
}

func (u *FindView) codeLine(gtx layout.Context, p *previewState, file, line string) layout.Dimensions {
	line = strings.ReplaceAll(line, "\t", "    ")
	if p.lexed != file {
		p.lexed, p.lexer, p.lines = file, highlight.Lexer(file), map[string][]highlight.Span{}
	}
	plain := func(ink color.NRGBA, s string) layout.Widget {
		return u.Label(theme.FontMono, theme.TextSizeMono, ink, s).Layout
	}
	if p.lexer == nil {
		return plain(theme.Text, line)(gtx)
	}
	spans, ok := p.lines[line]
	if !ok {
		spans = highlight.Line(p.lexer, line)
		p.lines[line] = spans
	}
	runes := []rune(line)
	var pieces []layout.FlexChild
	at := 0
	for _, sp := range spans {
		from, to := max(sp.Start, at), min(sp.End, len(runes))
		if to <= from {
			continue
		}
		if from > at {
			pieces = append(pieces, layout.Rigid(plain(u.CodeInk(highlight.Plain), string(runes[at:from]))))
		}
		pieces = append(pieces, layout.Rigid(plain(u.CodeInk(sp.Kind), string(runes[from:to]))))
		at = to
	}
	if at < len(runes) {
		pieces = append(pieces, layout.Rigid(plain(u.CodeInk(highlight.Plain), string(runes[at:]))))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, pieces...)
}

func (p *previewState) viewport() (start, end float32) {
	if p.total <= 0 {
		return 0, 1
	}
	return float32(p.from-1) / float32(p.total), min(float32(p.from-1+p.rows)/float32(p.total), 1)
}

func (u *FindView) worktreeTag(gtx layout.Context, id, name string) layout.Dimensions {
	return kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.TagFace(gtx, gtx.Constraints.Min, theme.Text)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 5, Right: 5, Top: 1, Bottom: 1}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, name).Layout)
			})
	})(gtx)
}
