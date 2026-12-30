package codeview

import (
	"image/color"
	"math"
	"regexp"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/display"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"golang.org/x/image/math/fixed"
)

type MdStyle struct {
	Body                              unit.Sp
	Face, Mono, MonoStrong, TableFace font.Font
	Text, Strong                      font.Weight
	Line                              float32
	Head                              [6]MdHeadStyle
	HeadNumbers                       bool
	Gap, ItemGap, RuleGap             float32
	Collapse                          bool
	RuleBar                           float32
	MarkerWidth, BulletPad            float32
	Bullets                           [3]string
	Marker                            color.NRGBA
	MarkerEnd                         float32
	BulletSize, BulletTop             float32
	Code, TableCode                   float32
	CodeColour                        color.NRGBA
	CodeBox                           ProseBox
	CodeComment                       color.NRGBA
	Mark, MarkSelected, Written       color.NRGBA
	CaretColour                       color.NRGBA
	CaretWidth                        unit.Dp
	SelectEnd                         float32
	LinkLine                          bool
	Browser                           bool
	QuoteBar                          unit.Dp
	QuoteBarColour                    color.NRGBA
	QuotePad                          float32
	QuoteRight                        float32
	QuoteDim                          bool
	QuoteItalic                       bool
	Table                             MdTableStyle
	Pre                               MdPreStyle
	Open                              MdPreStyle
	OpenInk                           color.NRGBA
	Top                               unit.Dp
	Measures                          [3]float32
}

type MdHeadStyle struct {
	Size, Line   float32
	Weight       font.Weight
	Above, Below float32
	Rule, Dim    bool
	RulePad      float32
}

type MdTableStyle struct {
	Size, Line, PadX, PadY float32
	HeadSize               float32
	HeadWeight             font.Weight
	HeadDim                bool
	Cap, Max               float32
	Grid                   bool
}

type MdPreStyle struct {
	Size, Line, PadX, PadY float32
	Radius                 unit.Dp
	NoEdge                 bool
	Fill                   color.NRGBA
}

const mdLargeDisplay = 100

func MdDisplaySize(d display.Info) int {
	if !d.BuiltIn && d.PointsPerInch() >= mdLargeDisplay {
		return uiview.MdBodyLarge
	}
	return uiview.MdBodyDefault
}

func mdAutoSize(look string, ui font.Typeface, d display.Info) int {
	size := MdDisplaySize(d)
	if look != core.MDFaceQuiet || ui == theme.UIAlt {
		size++
	}
	return size
}

func MdBody(e core.EditorSettings, ui font.Typeface, d display.Info) int {
	if !e.MDSizeAuto() {
		return int(e.MarkdownSizeFixed)
	}
	return min(max(mdAutoSize(uiview.MdLook(e), ui, d)+e.MarkdownSizeStep, core.MDSizeMin), core.MDSizeMax)
}

func (u *CodeView) SetDisplay(d display.Info) { u.Display = d }

func (u *CodeView) MdBodySize() unit.Sp {
	return unit.Sp(MdBody(u.MdReading(), theme.CurrentUI(), u.Display))
}

func (u *CodeView) mdMeasure() float32 {
	st := u.mdFileStyle()
	switch u.MdReading().MDWidth() {
	case core.MDWidthFull:
		return 0
	case core.MDWidthNarrow:
		return st.Measures[0]
	case core.MDWidthWide:
		return st.Measures[2]
	}
	return st.Measures[1]
}

func mdWeights(mode theme.Mode) (text, strong font.Weight) {
	if mode == theme.Light {
		return font.Medium, font.Bold
	}
	return font.Normal, font.SemiBold
}

func mdCodeScale(family string) float32 {
	if theme.MonoFamily(family) == theme.MonoAlt {
		return 1
	}
	return 0.94
}

type MdStyleKey struct {
	Mode         theme.Mode
	Look         string
	Face         font.Font
	Mono, Weight string
	Body         unit.Sp
}

func (u *CodeView) mdFileStyle() *MdStyle {
	key := MdStyleKey{theme.Current(), uiview.MdLook(u.MdReading()), theme.FontUI, u.State().Settings.TerminalFont, u.EditorWeight(), u.MdBodySize()}
	if u.MdRef().file != nil && u.MdRef().fileKey == key {
		return u.MdRef().file
	}
	u.MdRef().file, u.MdRef().fileKey = MdStyleOf(key), key
	return u.MdRef().file
}

func MdStyleOf(k MdStyleKey) *MdStyle {
	switch k.Look {
	case core.MDFaceBook:
		return bookStyle(k)
	case core.MDFaceWriter:
		return writerStyle(k)
	}
	return QuietStyle(k)
}

func mdMeasures(medium float32) [3]float32 {
	return [3]float32{float32(math.Round(float64(medium * 34 / 38))), medium, float32(math.Round(float64(medium * 44 / 38)))}
}

func QuietStyle(k MdStyleKey) *MdStyle {
	text, strong := mdWeights(k.Mode)
	mono := theme.MonoFont(k.Mono, k.Weight, false)
	st := &MdStyle{
		Body: k.Body,
		Face: k.Face, TableFace: k.Face, Mono: mono, MonoStrong: theme.MonoFont(k.Mono, k.Weight, true),
		Text: text, Strong: strong,
		Line: 1.6,
		Head: mdHeads([4]MdHeadStyle{
			{Size: 1.75, Line: 1.2, Weight: font.Bold, Above: 0, Below: 0.8},
			{Size: 1.375, Line: 1.3, Weight: strong, Above: 2.3, Below: 0.65},
			{Size: 1.125, Line: 1.4, Weight: strong, Above: 1.8, Below: 0.5},
			{Size: 1, Line: 1.5, Weight: strong, Above: 1.5, Below: 0.35},
		}),
		HeadNumbers: true,
		Gap:         0.85, ItemGap: 0.45, RuleGap: 1.5,
		MarkerWidth: 1.5, BulletPad: 0.35,
		Bullets: [3]string{"•", "◦", "▪"},
		Marker:  theme.TextFaint,
		Code:    mdCodeScale(k.Mono),
		CodeBox: ProseBox{Fill: theme.CodeBox, PadX: 0.22, PadY: 0.08, Radius: 4},
		Mark:    SyntaxKindColour(highlight.Marker), MarkSelected: theme.TextDim, Written: theme.TextDim, CaretColour: theme.Accent, CaretWidth: 1.5, SelectEnd: 0.5,
		LinkLine: true,
		QuoteBar: 3, QuotePad: 1,
		Table:    MdTableStyle{Size: 0.94, Line: 1.5, PadX: 0.95, PadY: 0.6, HeadSize: 0.9, HeadWeight: font.SemiBold, HeadDim: true, Cap: 21, Max: 1.5},
		Pre:      MdPreStyle{Size: 0.88, Line: 1.6, PadX: 1.15, PadY: 0.9, Radius: 8},
		Top:      44,
		Measures: mdMeasures(mdMeasureDefault),
	}
	st.openLike(st.Pre)
	return st
}

func mdHeads(four [4]MdHeadStyle) [6]MdHeadStyle {
	deep := four[3]
	deep.Dim = true
	return [6]MdHeadStyle{four[0], four[1], four[2], four[3], deep, deep}
}

const mdMeasureDefault = 38

func bookStyle(k MdStyleKey) *MdStyle {
	text, strong := mdWeights(k.Mode)
	st := QuietStyle(k)
	st.Face = theme.Face(theme.Serif)
	st.Head = mdHeads([4]MdHeadStyle{
		{Size: 1.75, Line: 1.18, Weight: strong, Above: 0, Below: 0.75},
		{Size: 1.375, Line: 1.25, Weight: strong, Above: 2.2, Below: 0.55},
		{Size: 1.125, Line: 1.35, Weight: strong, Above: 1.7, Below: 0.4},
		{Size: 1, Line: 1.5, Weight: strong, Above: 1.4, Below: 0.25},
	})
	st.Text, st.Strong = text, strong
	st.Gap, st.ItemGap = 0.8, 0.4
	st.MarkerWidth, st.BulletPad = 1.4, 0.3
	st.Code = mdCodeScale(k.Mono) * 0.9 / 0.94
	st.TableCode = mdCodeScale(k.Mono)
	st.QuoteItalic = true
	st.Table = MdTableStyle{Size: 0.88, Line: 1.5, PadX: 1, PadY: 0.65, HeadSize: 0.92, HeadWeight: font.SemiBold, HeadDim: true, Cap: 22, Max: 1.5}
	st.Pre = MdPreStyle{Size: 0.84, Line: 1.6, PadX: 1.2, PadY: 0.95, Radius: 8}
	st.openLike(st.Pre)
	st.Top = 48
	return st
}

func writerStyle(k MdStyleKey) *MdStyle {
	_, strong := mdWeights(k.Mode)
	st := QuietStyle(k)
	st.Face = theme.Face(theme.UIAlt)
	st.TableFace = st.Face
	st.Mono = theme.Face(theme.MonoWriter)
	st.Mono.Weight = theme.MonoFont(k.Mono, k.Weight, false).Weight
	st.MonoStrong = st.Mono
	st.MonoStrong.Weight = font.SemiBold
	st.Head = mdHeads([4]MdHeadStyle{
		{Size: 1.45, Line: 1.25, Weight: font.Bold, Above: 0, Below: 0.9},
		{Size: 1.2, Line: 1.35, Weight: font.Bold, Above: 2.4, Below: 0.7},
		{Size: 1, Line: 1.5, Weight: font.Bold, Above: 1.9, Below: 0.45},
		{Size: 1, Line: 1.5, Weight: strong, Above: 1.5, Below: 0.3, Dim: true},
	})
	st.MarkerWidth, st.BulletPad = 1.45, 0.3
	st.Code = 0.94
	box := theme.Text
	box.A = 14
	if k.Mode == theme.Dark {
		box.A = 18
	}
	st.CodeBox = ProseBox{Fill: box, PadX: 0.2, PadY: 0.08, Radius: 3}
	st.QuoteBar, st.QuoteBarColour = 2, theme.Text
	st.Table = MdTableStyle{Size: 0.92, Line: 1.55, PadX: 1, PadY: 0.6, HeadSize: 1, HeadWeight: strong, Cap: 21, Max: 1.5}
	st.Pre = MdPreStyle{Size: 0.88, Line: 1.6, PadX: 1.1, PadY: 0.9, Radius: 3, NoEdge: true}
	st.openLike(st.Pre)
	st.Measures = mdMeasures(36)
	return st
}

const talkBody = 14

func (u *CodeView) mdTalkStyle() *MdStyle {
	key := MdStyleKey{Mode: theme.Current(), Face: theme.FontUI, Mono: u.State().Settings.TerminalFont, Weight: u.EditorWeight()}
	if u.MdRef().talk != nil && u.MdRef().talkKey == key {
		return u.MdRef().talk
	}
	u.MdRef().talk, u.MdRef().talkKey = TalkStyle(key), key
	return u.MdRef().talk
}

func TalkStyle(k MdStyleKey) *MdStyle {
	text, strong := mdWeights(k.Mode)
	px := func(n float32) float32 { return n / talkBody }
	drawn := func(em float32) float32 { return float32(math.Round(float64(em * talkBody))) }
	head := func(em float32, rule bool) MdHeadStyle {
		h := MdHeadStyle{Size: em, Line: 1.25 * em * talkBody / drawn(em), Weight: strong, Above: px(24), Below: px(16)}
		if rule {
			h.Rule, h.RulePad = true, 0.3
		}
		return h
	}
	muted := head(0.85, false)
	muted.Dim = true
	const code = 0.85
	return &MdStyle{
		Body: talkBody,
		Face: k.Face, TableFace: k.Face, Mono: theme.MonoFont(k.Mono, k.Weight, false), MonoStrong: theme.MonoFont(k.Mono, k.Weight, true),
		Text: text, Strong: strong,
		Line:     1.5,
		Head:     [6]MdHeadStyle{head(2, true), head(1.5, true), head(1.25, false), head(1, false), head(0.875, false), muted},
		Gap:      px(16),
		Collapse: true,
		ItemGap:  0.25,
		RuleGap:  px(24), RuleBar: 0.25,
		MarkerWidth: px(24), BulletPad: px(8.1), BulletSize: px(4.94), BulletTop: px(9.17),
		Marker:    theme.Text,
		MarkerEnd: 0.28,
		Code:      code,
		CodeBox:   ProseBox{Fill: theme.CodeBoxCard, PadX: 0.4, PadY: 0.04, Radius: 6},
		LinkLine:  true,
		Browser:   true,
		QuoteBar:  3, QuotePad: 1, QuoteRight: 1, QuoteDim: true,
		Table: MdTableStyle{Size: 1, Line: 1.5, PadX: px(13), PadY: px(6), HeadSize: 1, HeadWeight: strong, Cap: talkNoCap, Max: 1, Grid: true},
		Pre:   MdPreStyle{Size: code, Line: 1.45 * code * talkBody / drawn(code), PadX: 16 / drawn(code), PadY: 16 / drawn(code), Radius: 6, NoEdge: true, Fill: theme.CodeBox},
	}
}

const talkNoCap = 1e4

func (u *CodeView) mdStyle() *MdStyle {
	if u.MdRef().style != nil {
		return u.MdRef().style
	}
	return u.mdTalkStyle()
}

func (st *MdStyle) BlockGap(prev, cur markdown.Block, tight bool) float32 {
	if !st.Collapse {
		return st.Gap
	}
	below := st.Gap
	switch {
	case prev.Kind == markdown.Heading:
		below = st.HeadStyle(prev.Level).Below
	case prev.Kind == markdown.Rule:
		below = st.RuleGap
	case prev.Kind == markdown.Paragraph && tight:
		below = 0
	}
	return max(below, st.blockAbove(cur))
}

func (st *MdStyle) blockAbove(b markdown.Block) float32 {
	if !st.Collapse {
		return 0
	}
	switch b.Kind {
	case markdown.Heading:
		return st.HeadStyle(b.Level).Above
	case markdown.Rule:
		return st.RuleGap
	}
	return 0
}

func (st *MdStyle) Size(share float32) unit.Sp {
	return unit.Sp(math.Round(float64(float32(st.Body) * share)))
}

func (st *MdStyle) Em(gtx layout.Context, n float32) int {
	return EmPx(gtx, st.Body, n)
}

func EmPx(gtx layout.Context, size unit.Sp, n float32) int {
	return int(math.Round(float64(n) * float64(gtx.Sp(size))))
}

func (st *MdStyle) HeadStyle(level int) MdHeadStyle {
	return st.Head[min(max(level, 1), len(st.Head))-1]
}

func (st *MdStyle) CodeSize(size unit.Sp) unit.Sp {
	return unit.Sp(math.Round(float64(float32(size) * st.Code)))
}

func (st *MdStyle) TableSize() unit.Sp { return st.Size(st.Table.Size) }

func (st *MdStyle) TableHeadSize() unit.Sp {
	return unit.Sp(math.Round(float64(float32(st.TableSize()) * st.Table.HeadSize)))
}

func (st *MdStyle) PreSize() unit.Sp { return st.Size(st.Pre.Size) }

func (st *MdStyle) OpenSize() unit.Sp { return st.Size(st.Open.Size) }

func (st *MdStyle) openLike(pre MdPreStyle) {
	st.Open, st.OpenInk = pre, SyntaxKindColour(highlight.Plain)
	st.Open.Fill = theme.Surface
}

func (st *MdStyle) under(kind liveKind) color.NRGBA {
	if kind == liveOpen {
		return st.Open.Fill
	}
	return theme.Bg
}

type MdSetting struct {
	Size           unit.Sp
	Colour         color.NRGBA
	Weight, Strong font.Weight
	Lead           ProseLeading
	Heading        bool
	Face           font.Font
	Code           float32
	Italic         bool
}

type mdStrutKey struct {
	font   font.Font
	px     int
	shaper *text.Shaper
}

type mdStrut struct {
	ascent, descent int
	advance         fixed.Int26_6
}

func (u *CodeView) strut(gtx layout.Context, f font.Font, size unit.Sp) mdStrut {
	key := mdStrutKey{f, gtx.Sp(size), u.Th.Shaper}
	if s, ok := u.MdRef().struts[key]; ok {
		return s
	}
	if u.MdRef().struts == nil {
		u.MdRef().struts = map[mdStrutKey]mdStrut{}
	}
	u.Th.Shaper.LayoutString(text.Parameters{Font: f, PxPerEm: fixed.I(key.px), MaxWidth: 1 << 24, Locale: gtx.Locale}, "0")
	var s mdStrut
	for g, ok := u.Th.Shaper.NextGlyph(); ok; g, ok = u.Th.Shaper.NextGlyph() {
		s = mdStrut{ascent: g.Ascent.Ceil(), descent: g.Descent.Ceil(), advance: g.Advance}
	}
	u.MdRef().struts[key] = s
	return s
}

func (u *CodeView) mdLead(gtx layout.Context, f font.Font, size unit.Sp, line float32) ProseLeading {
	if line == 0 {
		return ProseLeading{}
	}
	s := u.strut(gtx, f, size)
	return ProseLeading{Px: EmPx(gtx, size, line), Ascent: s.ascent, Descent: s.descent}
}

func (u *CodeView) BodyRun(gtx layout.Context, st *MdStyle, colour color.NRGBA) MdSetting {
	f := st.Face
	f.Weight = st.Text
	run := MdSetting{Size: st.Body, Colour: colour, Weight: st.Text, Strong: st.Strong, Lead: u.mdLead(gtx, f, st.Body, st.Line), Italic: st.QuoteItalic && u.MdRef().quoted > 0}
	run.Lead.Browser = st.Browser
	return run
}

func (u *CodeView) openRun(gtx layout.Context, st *MdStyle) MdSetting {
	size := st.OpenSize()
	run := MdSetting{Size: size, Colour: st.OpenInk, Weight: st.Mono.Weight, Face: st.Mono, Lead: u.mdLead(gtx, st.Mono, size, st.Open.Line)}
	if stems := u.StemTable(gtx, st.Mono, size); stems != nil {
		run.Lead.Cell, run.Lead.Stems = u.strut(gtx, st.Mono, size).advance.Ceil(), stems
	}
	return run
}

func (u *CodeView) HeadRun(gtx layout.Context, st *MdStyle, level int, colour color.NRGBA) MdSetting {
	h := st.HeadStyle(level)
	if h.Dim {
		colour = theme.TextDim
	}
	f := st.Face
	f.Weight = h.Weight
	size := st.Size(h.Size)
	run := MdSetting{Size: size, Colour: colour, Weight: h.Weight, Strong: h.Weight, Lead: u.mdLead(gtx, f, size, h.Line), Heading: true}
	run.Lead.Browser = st.Browser
	return run
}

func (u *CodeView) TableRun(gtx layout.Context, st *MdStyle, header bool, align proseAlign) MdSetting {
	f := st.TableFace
	run := MdSetting{Size: st.TableSize(), Colour: theme.Text, Weight: st.Text, Strong: st.Strong}
	if header {
		run = MdSetting{Size: st.TableHeadSize(), Colour: theme.Text, Weight: st.Table.HeadWeight, Strong: st.Table.HeadWeight}
		if st.Table.HeadDim {
			run.Colour = theme.TextDim
		}
	}
	run.Face, run.Code = f, st.TableCode
	f.Weight = run.Weight
	run.Lead = u.mdLead(gtx, f, run.Size, st.Table.Line)
	run.Lead.Align, run.Lead.Browser = align, st.Browser
	return run
}

func (st *MdStyle) Span(x markdown.Inline, run MdSetting) ProseSpan {
	s := ProseSpan{Font: st.Face, Size: run.Size, Color: run.Colour, Text: x.Text}
	if run.Face.Typeface != "" {
		s.Font = run.Face
	}
	s.Font.Weight = run.Weight
	if x.Bold {
		s.Font.Weight = run.Strong
	}
	if x.Code {
		s.Font = st.Mono
		if x.Bold {
			s.Font = st.MonoStrong
		}
		s.Size = st.CodeSize(run.Size)
		if run.Code > 0 {
			s.Size = unit.Sp(math.Round(float64(float32(run.Size) * run.Code)))
		}
		s.Whole = true
		switch {
		case run.Heading:
			s.Font.Weight = run.Weight
		default:
			if st.CodeColour.A != 0 {
				s.Color = st.CodeColour
			}
			s.Box = st.CodeBox
		}
	}
	if x.Italic || run.Italic {
		s.Font.Style = font.Italic
	}
	if x.Strike {
		s.Color = theme.TextFaint
		s.Strike = ProseStrike(theme.TextFaint)
	}
	if x.Link != "" {
		s.Color = theme.Accent
		s.Link = x.Link
		if st.LinkLine {
			s.Under = ProseUnderline(theme.Accent)
		}
	}
	return s
}

var headNumberRE = regexp.MustCompile(`^\d+(?:\.\d+)+\.?\s|^\d+\.\s`)

func HeadNumber(text string) int {
	m := headNumberRE.FindString(text)
	if m == "" {
		return 0
	}
	return utf8.RuneCountInString(m) - 1
}
