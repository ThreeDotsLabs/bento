package ui

import (
	"image/color"
	"math"
	"regexp"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/display"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type mdStyle struct {
	Body                              unit.Sp
	Face, Mono, MonoStrong, TableFace font.Font
	Text, Strong                      font.Weight
	Line                              float32
	Head                              [6]mdHeadStyle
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
	CodeBox                           proseBox
	LinkLine                          bool
	Browser                           bool
	QuoteBar                          unit.Dp
	QuoteBarColour                    color.NRGBA
	QuotePad                          float32
	QuoteRight                        float32
	QuoteDim                          bool
	QuoteItalic                       bool
	Table                             mdTableStyle
	Pre                               mdPreStyle
	Top                               unit.Dp
	Measures                          [3]float32
}

type mdHeadStyle struct {
	Size, Line   float32
	Weight       font.Weight
	Above, Below float32
	Rule, Dim    bool
	RulePad      float32
}

type mdTableStyle struct {
	Size, Line, PadX, PadY float32
	HeadSize               float32
	HeadWeight             font.Weight
	HeadDim                bool
	Cap, Max               float32
	Grid                   bool
}

type mdPreStyle struct {
	Size, Line, PadX, PadY float32
	Radius                 unit.Dp
	NoEdge                 bool
	Fill                   color.NRGBA
}

const (
	mdBodyDefault = 16
	mdBodyLarge   = 18
)

const mdLargeDisplay = 100

func mdDisplaySize(d display.Info) int {
	if !d.BuiltIn && d.PointsPerInch() >= mdLargeDisplay {
		return mdBodyLarge
	}
	return mdBodyDefault
}

func mdAutoSize(look string, ui font.Typeface, d display.Info) int {
	size := mdDisplaySize(d)
	if look != core.MDFaceQuiet || ui == theme.UIAlt {
		size++
	}
	return size
}

func mdBody(e core.EditorSettings, ui font.Typeface, d display.Info) int {
	if !e.MDSizeAuto() {
		return int(e.MarkdownSizeFixed)
	}
	return min(max(mdAutoSize(mdLook(e), ui, d)+e.MarkdownSizeStep, core.MDSizeMin), core.MDSizeMax)
}

func mdLook(e core.EditorSettings) string {
	switch f := e.MDFace(); f {
	case core.MDFaceBook, core.MDFaceWriter:
		return f
	}
	return core.MDFaceQuiet
}

func (u *UI) SetDisplay(d display.Info) { u.display = d }

func (u *UI) mdReading() core.EditorSettings {
	e := u.state.Settings.Editor
	if u.dialog.kind == dialogSettings && u.settings.editor.mdLoaded {
		u.settings.editor.stageReading(&e)
	}
	return e
}

func (u *UI) mdBodySize() unit.Sp {
	return unit.Sp(mdBody(u.mdReading(), theme.CurrentUI(), u.display))
}

func (u *UI) mdMeasure() float32 {
	st := u.mdFileStyle()
	switch u.mdReading().MDWidth() {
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

type mdStyleKey struct {
	mode         theme.Mode
	look         string
	face         font.Font
	mono, weight string
	body         unit.Sp
}

func (u *UI) mdFileStyle() *mdStyle {
	key := mdStyleKey{theme.Current(), mdLook(u.mdReading()), theme.FontUI, u.state.Settings.TerminalFont, u.editorWeight(), u.mdBodySize()}
	if u.md.file != nil && u.md.fileKey == key {
		return u.md.file
	}
	u.md.file, u.md.fileKey = mdStyleOf(key), key
	return u.md.file
}

func mdStyleOf(k mdStyleKey) *mdStyle {
	switch k.look {
	case core.MDFaceBook:
		return bookStyle(k)
	case core.MDFaceWriter:
		return writerStyle(k)
	}
	return quietStyle(k)
}

func mdMeasures(medium float32) [3]float32 {
	return [3]float32{float32(math.Round(float64(medium * 34 / 38))), medium, float32(math.Round(float64(medium * 44 / 38)))}
}

func quietStyle(k mdStyleKey) *mdStyle {
	text, strong := mdWeights(k.mode)
	mono := theme.MonoFont(k.mono, k.weight, false)
	return &mdStyle{
		Body: k.body,
		Face: k.face, TableFace: k.face, Mono: mono, MonoStrong: theme.MonoFont(k.mono, k.weight, true),
		Text: text, Strong: strong,
		Line: 1.6,
		Head: mdHeads([4]mdHeadStyle{
			{Size: 1.75, Line: 1.2, Weight: font.Bold, Above: 0, Below: 0.8},
			{Size: 1.375, Line: 1.3, Weight: strong, Above: 2.3, Below: 0.65},
			{Size: 1.125, Line: 1.4, Weight: strong, Above: 1.8, Below: 0.5},
			{Size: 1, Line: 1.5, Weight: strong, Above: 1.5, Below: 0.35},
		}),
		HeadNumbers: true,
		Gap:         0.85, ItemGap: 0.45, RuleGap: 1.5,
		MarkerWidth: 1.5, BulletPad: 0.35,
		Bullets:  [3]string{"•", "◦", "▪"},
		Marker:   theme.TextFaint,
		Code:     mdCodeScale(k.mono),
		CodeBox:  proseBox{Fill: theme.CodeBox, PadX: 0.22, PadY: 0.08, Radius: 4},
		LinkLine: true,
		QuoteBar: 3, QuotePad: 1,
		Table:    mdTableStyle{Size: 0.94, Line: 1.5, PadX: 0.95, PadY: 0.6, HeadSize: 0.9, HeadWeight: font.SemiBold, HeadDim: true, Cap: 21, Max: 1.5},
		Pre:      mdPreStyle{Size: 0.88, Line: 1.6, PadX: 1.15, PadY: 0.9, Radius: 8},
		Top:      44,
		Measures: mdMeasures(mdMeasureDefault),
	}
}

func mdHeads(four [4]mdHeadStyle) [6]mdHeadStyle {
	deep := four[3]
	deep.Dim = true
	return [6]mdHeadStyle{four[0], four[1], four[2], four[3], deep, deep}
}

const mdMeasureDefault = 38

func bookStyle(k mdStyleKey) *mdStyle {
	text, strong := mdWeights(k.mode)
	st := quietStyle(k)
	st.Face = theme.Face(theme.Serif)
	st.Head = mdHeads([4]mdHeadStyle{
		{Size: 1.75, Line: 1.18, Weight: strong, Above: 0, Below: 0.75},
		{Size: 1.375, Line: 1.25, Weight: strong, Above: 2.2, Below: 0.55},
		{Size: 1.125, Line: 1.35, Weight: strong, Above: 1.7, Below: 0.4},
		{Size: 1, Line: 1.5, Weight: strong, Above: 1.4, Below: 0.25},
	})
	st.Text, st.Strong = text, strong
	st.Gap, st.ItemGap = 0.8, 0.4
	st.MarkerWidth, st.BulletPad = 1.4, 0.3
	st.Code = mdCodeScale(k.mono) * 0.9 / 0.94
	st.TableCode = mdCodeScale(k.mono)
	st.QuoteItalic = true
	st.Table = mdTableStyle{Size: 0.88, Line: 1.5, PadX: 1, PadY: 0.65, HeadSize: 0.92, HeadWeight: font.SemiBold, HeadDim: true, Cap: 22, Max: 1.5}
	st.Pre = mdPreStyle{Size: 0.84, Line: 1.6, PadX: 1.2, PadY: 0.95, Radius: 8}
	st.Top = 48
	return st
}

func writerStyle(k mdStyleKey) *mdStyle {
	_, strong := mdWeights(k.mode)
	st := quietStyle(k)
	st.Face = theme.Face(theme.UIAlt)
	st.TableFace = st.Face
	st.Mono = theme.Face(theme.MonoWriter)
	st.Mono.Weight = theme.MonoFont(k.mono, k.weight, false).Weight
	st.MonoStrong = st.Mono
	st.MonoStrong.Weight = font.SemiBold
	st.Head = mdHeads([4]mdHeadStyle{
		{Size: 1.45, Line: 1.25, Weight: font.Bold, Above: 0, Below: 0.9},
		{Size: 1.2, Line: 1.35, Weight: font.Bold, Above: 2.4, Below: 0.7},
		{Size: 1, Line: 1.5, Weight: font.Bold, Above: 1.9, Below: 0.45},
		{Size: 1, Line: 1.5, Weight: strong, Above: 1.5, Below: 0.3, Dim: true},
	})
	st.MarkerWidth, st.BulletPad = 1.45, 0.3
	st.Code = 0.94
	box := theme.Text
	box.A = 14
	if k.mode == theme.Dark {
		box.A = 18
	}
	st.CodeBox = proseBox{Fill: box, PadX: 0.2, PadY: 0.08, Radius: 3}
	st.QuoteBar, st.QuoteBarColour = 2, theme.Text
	st.Table = mdTableStyle{Size: 0.92, Line: 1.55, PadX: 1, PadY: 0.6, HeadSize: 1, HeadWeight: strong, Cap: 21, Max: 1.5}
	st.Pre = mdPreStyle{Size: 0.88, Line: 1.6, PadX: 1.1, PadY: 0.9, Radius: 3, NoEdge: true}
	st.Measures = mdMeasures(36)
	return st
}

const talkBody = 14

func (u *UI) mdTalkStyle() *mdStyle {
	key := mdStyleKey{mode: theme.Current(), face: theme.FontUI, mono: u.state.Settings.TerminalFont, weight: u.editorWeight()}
	if u.md.talk != nil && u.md.talkKey == key {
		return u.md.talk
	}
	u.md.talk, u.md.talkKey = talkStyle(key), key
	return u.md.talk
}

func talkStyle(k mdStyleKey) *mdStyle {
	text, strong := mdWeights(k.mode)
	px := func(n float32) float32 { return n / talkBody }
	drawn := func(em float32) float32 { return float32(math.Round(float64(em * talkBody))) }
	head := func(em float32, rule bool) mdHeadStyle {
		h := mdHeadStyle{Size: em, Line: 1.25 * em * talkBody / drawn(em), Weight: strong, Above: px(24), Below: px(16)}
		if rule {
			h.Rule, h.RulePad = true, 0.3
		}
		return h
	}
	muted := head(0.85, false)
	muted.Dim = true
	const code = 0.85
	return &mdStyle{
		Body: talkBody,
		Face: k.face, TableFace: k.face, Mono: theme.MonoFont(k.mono, k.weight, false), MonoStrong: theme.MonoFont(k.mono, k.weight, true),
		Text: text, Strong: strong,
		Line:     1.5,
		Head:     [6]mdHeadStyle{head(2, true), head(1.5, true), head(1.25, false), head(1, false), head(0.875, false), muted},
		Gap:      px(16),
		Collapse: true,
		ItemGap:  0.25,
		RuleGap:  px(24), RuleBar: 0.25,
		MarkerWidth: px(24), BulletPad: px(8.1), BulletSize: px(4.94), BulletTop: px(9.17),
		Marker:    theme.Text,
		MarkerEnd: 0.28,
		Code:      code,
		CodeBox:   proseBox{Fill: theme.CodeBoxCard, PadX: 0.4, PadY: 0.04, Radius: 6},
		LinkLine:  true,
		Browser:   true,
		QuoteBar:  3, QuotePad: 1, QuoteRight: 1, QuoteDim: true,
		Table: mdTableStyle{Size: 1, Line: 1.5, PadX: px(13), PadY: px(6), HeadSize: 1, HeadWeight: strong, Cap: talkNoCap, Max: 1, Grid: true},
		Pre:   mdPreStyle{Size: code, Line: 1.45 * code * talkBody / drawn(code), PadX: 16 / drawn(code), PadY: 16 / drawn(code), Radius: 6, NoEdge: true, Fill: theme.CodeBox},
	}
}

const talkNoCap = 1e4

func (u *UI) mdStyle() *mdStyle {
	if u.md.style != nil {
		return u.md.style
	}
	return u.mdTalkStyle()
}

func (st *mdStyle) blockGap(prev, cur markdown.Block, tight bool) float32 {
	if !st.Collapse {
		return st.Gap
	}
	below := st.Gap
	switch {
	case prev.Kind == markdown.Heading:
		below = st.head(prev.Level).Below
	case prev.Kind == markdown.Rule:
		below = st.RuleGap
	case prev.Kind == markdown.Paragraph && tight:
		below = 0
	}
	return max(below, st.blockAbove(cur))
}

func (st *mdStyle) blockAbove(b markdown.Block) float32 {
	if !st.Collapse {
		return 0
	}
	switch b.Kind {
	case markdown.Heading:
		return st.head(b.Level).Above
	case markdown.Rule:
		return st.RuleGap
	}
	return 0
}

func (st *mdStyle) size(share float32) unit.Sp {
	return unit.Sp(math.Round(float64(float32(st.Body) * share)))
}

func (st *mdStyle) em(gtx layout.Context, n float32) int {
	return emPx(gtx, st.Body, n)
}

func emPx(gtx layout.Context, size unit.Sp, n float32) int {
	return int(math.Round(float64(n) * float64(gtx.Sp(size))))
}

func (st *mdStyle) head(level int) mdHeadStyle {
	return st.Head[min(max(level, 1), len(st.Head))-1]
}

func (st *mdStyle) codeSize(size unit.Sp) unit.Sp {
	return unit.Sp(math.Round(float64(float32(size) * st.Code)))
}

func (st *mdStyle) tableSize() unit.Sp { return st.size(st.Table.Size) }

func (st *mdStyle) tableHeadSize() unit.Sp {
	return unit.Sp(math.Round(float64(float32(st.tableSize()) * st.Table.HeadSize)))
}

func (st *mdStyle) preSize() unit.Sp { return st.size(st.Pre.Size) }

type mdSetting struct {
	Size           unit.Sp
	Colour         color.NRGBA
	Weight, Strong font.Weight
	Lead           proseLeading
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

func (u *UI) strut(gtx layout.Context, f font.Font, size unit.Sp) mdStrut {
	key := mdStrutKey{f, gtx.Sp(size), u.th.Shaper}
	if s, ok := u.md.struts[key]; ok {
		return s
	}
	if u.md.struts == nil {
		u.md.struts = map[mdStrutKey]mdStrut{}
	}
	u.th.Shaper.LayoutString(text.Parameters{Font: f, PxPerEm: fixed.I(key.px), MaxWidth: 1 << 24, Locale: gtx.Locale}, "0")
	var s mdStrut
	for g, ok := u.th.Shaper.NextGlyph(); ok; g, ok = u.th.Shaper.NextGlyph() {
		s = mdStrut{ascent: g.Ascent.Ceil(), descent: g.Descent.Ceil(), advance: g.Advance}
	}
	u.md.struts[key] = s
	return s
}

func (u *UI) mdLead(gtx layout.Context, f font.Font, size unit.Sp, line float32) proseLeading {
	if line == 0 {
		return proseLeading{}
	}
	s := u.strut(gtx, f, size)
	return proseLeading{Px: emPx(gtx, size, line), Ascent: s.ascent, Descent: s.descent}
}

func (u *UI) bodyRun(gtx layout.Context, st *mdStyle, colour color.NRGBA) mdSetting {
	f := st.Face
	f.Weight = st.Text
	run := mdSetting{Size: st.Body, Colour: colour, Weight: st.Text, Strong: st.Strong, Lead: u.mdLead(gtx, f, st.Body, st.Line), Italic: st.QuoteItalic && u.md.quoted > 0}
	run.Lead.Browser = st.Browser
	return run
}

func (u *UI) headRun(gtx layout.Context, st *mdStyle, level int, colour color.NRGBA) mdSetting {
	h := st.head(level)
	if h.Dim {
		colour = theme.TextDim
	}
	f := st.Face
	f.Weight = h.Weight
	size := st.size(h.Size)
	run := mdSetting{Size: size, Colour: colour, Weight: h.Weight, Strong: h.Weight, Lead: u.mdLead(gtx, f, size, h.Line), Heading: true}
	run.Lead.Browser = st.Browser
	return run
}

func (u *UI) tableRun(gtx layout.Context, st *mdStyle, header bool, align proseAlign) mdSetting {
	f := st.TableFace
	run := mdSetting{Size: st.tableSize(), Colour: theme.Text, Weight: st.Text, Strong: st.Strong}
	if header {
		run = mdSetting{Size: st.tableHeadSize(), Colour: theme.Text, Weight: st.Table.HeadWeight, Strong: st.Table.HeadWeight}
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

func (st *mdStyle) span(x markdown.Inline, run mdSetting) proseSpan {
	s := proseSpan{Font: st.Face, Size: run.Size, Color: run.Colour, Text: x.Text}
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
		s.Size = st.codeSize(run.Size)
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
		s.Strike = proseStrike(theme.TextFaint)
	}
	if x.Link != "" {
		s.Color = theme.Accent
		s.Link = x.Link
		if st.LinkLine {
			s.Under = proseUnderline(theme.Accent)
		}
	}
	return s
}

var headNumberRE = regexp.MustCompile(`^\d+(?:\.\d+)+\.?\s|^\d+\.\s`)

func headNumber(text string) int {
	m := headNumberRE.FindString(text)
	if m == "" {
		return 0
	}
	return utf8.RuneCountInString(m) - 1
}
