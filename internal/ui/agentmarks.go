package ui

import (
	"image"
	"image/color"
	"strings"
	"sync"
	"unicode"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type markTone struct {
	ground, ink color.NRGBA
	shadeInk    color.NRGBA
}

type agentMark struct {
	glyph, shade vectorGlyph
	letter       string
	inset        float32
	light, dark  markTone
}

func (m agentMark) tone() markTone {
	if kit.LookDark() {
		return m.dark
	}
	return m.light
}

var agentMarks = map[core.AgentKind]agentMark{
	core.AgentClaude: {
		glyph: modelMarks["claude"],
		inset: 0.18,
		light: markTone{ground: claudeClay, ink: markWhite},
		dark:  markTone{ground: claudeClay, ink: markWhite},
	},
	core.AgentCodex: {
		glyph: modelMarks["openai"],
		inset: 0.18,
		light: markTone{ground: color.NRGBA{R: 0x1f, G: 0x23, B: 0x28, A: 0xff}, ink: markWhite},
		dark:  markTone{ground: color.NRGBA{R: 0xd8, G: 0xdd, B: 0xe5, A: 0xff}, ink: color.NRGBA{R: 0x2c, G: 0x30, B: 0x38, A: 0xff}},
	},
	core.AgentOpencode: {
		glyph: opencodeMark,
		shade: opencodeShade,
		inset: 0.16,
		light: markTone{ground: opencodeGround, ink: markWhite, shadeInk: opencodeShadeInk},
		dark:  markTone{ground: opencodeGround, ink: markWhite, shadeInk: opencodeShadeInk},
	},
}

var (
	markWhite        = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	claudeClay       = color.NRGBA{R: 0xd9, G: 0x77, B: 0x57, A: 0xff}
	opencodeGround   = color.NRGBA{R: 0x13, G: 0x10, B: 0x10, A: 0xff}
	opencodeShadeInk = color.NRGBA{R: 0x5a, G: 0x58, B: 0x58, A: 0xff}
	ownGround        = color.NRGBA{R: 0x5b, G: 0x63, B: 0x70, A: 0xff}
)

var (
	opencodeMark  = mustVectorEvenOdd("M210 60H90V240H210V60ZM270 300H30V0H270V300Z", 300)
	opencodeShade = mustVectorEvenOdd("M210 240H90V120H210V240Z", 300)
)

func mustVectorEvenOdd(d string, box float32) vectorGlyph {
	g := mustVector(d, box)
	g.segs = evenOdd(g.segs)
	return g
}

func agentMarkOf(kind core.AgentKind, name string) agentMark {
	if m, ok := agentMarks[kind]; ok {
		return m
	}
	word := strings.TrimSpace(name)
	if word == "" {
		word = strings.TrimPrefix(string(kind), core.OwnTypePrefix)
	}
	letter := "?"
	for _, r := range word {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			letter = string(unicode.ToUpper(r))
			break
		}
	}
	tone := markTone{ground: ownGround, ink: markWhite}
	return agentMark{letter: letter, inset: 0.18, light: tone, dark: tone}
}

func (u *UI) ProgramMark(gtx layout.Context, kind core.AgentKind, size unit.Dp) layout.Dimensions {
	return agentTile(gtx, agentMarkOf(kind, ""), gtx.Dp(size))
}

func agentTile(gtx layout.Context, m agentMark, side int) layout.Dimensions {
	t := m.tone()
	r := image.Rect(0, 0, side, side)
	radius := side * 28 / 100
	kit.FillRoundRectAt(gtx, r, t.ground, radius)
	in := int(float32(side)*m.inset + 0.5)
	defer op.Offset(image.Pt(in, in)).Push(gtx.Ops).Pop()
	agentGlyph(gtx, m, side-2*in)
	return layout.Dimensions{Size: r.Size()}
}

func agentGlyph(gtx layout.Context, m agentMark, side int) layout.Dimensions {
	t := m.tone()
	size := image.Pt(side, side)
	if m.letter != "" {
		return markLetter(gtx, m.letter, side, t.ink)
	}
	if m.shade.segs != nil {
		m.shade.layout(gtx, side, t.shadeInk)
	}
	m.glyph.layout(gtx, side, t.ink)
	return layout.Dimensions{Size: size}
}

func markLetter(gtx layout.Context, letter string, side int, ink color.NRGBA) layout.Dimensions {
	size := image.Pt(side, side)
	gtx.Constraints = layout.Exact(size)
	sp := unit.Sp(float32(side) * 0.95 / max(gtx.Metric.PxPerSp, 0.01))
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		rec := op.Record(gtx.Ops)
		paint.ColorOp{Color: ink}.Add(gtx.Ops)
		call := rec.Stop()
		l := widget.Label{MaxLines: 1, Alignment: text.Middle}
		return l.Layout(gtx, markShaper(), theme.FontUIBold, sp, letter, call)
	})
}

var (
	markShaperOnce sync.Once
	markShaperOf   *text.Shaper
)

func markShaper() *text.Shaper {
	markShaperOnce.Do(func() {
		faces, err := theme.Faces()
		if err != nil {
			panic("agent marks: bento's faces: " + err.Error())
		}
		markShaperOf = text.NewShaper(text.WithCollection(faces), text.NoSystemFonts())
	})
	return markShaperOf
}

func askerKind(title string) (core.AgentKind, bool) {
	words := strings.Fields(strings.ToLower(title))
	if len(words) == 0 {
		return "", false
	}
	if k := core.AgentKind(words[0]); k.BuiltIn() {
		return k, true
	}
	if len(words) > 1 && words[1] == "wants" && !strings.Contains(words[0], "'") && words[0] != "the" {
		return core.AgentKind(words[0]), true
	}
	return "", false
}
