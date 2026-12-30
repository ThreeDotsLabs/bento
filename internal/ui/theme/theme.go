package theme

import (
	"embed"
	"errors"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"sync"

	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

//go:embed fonts/*.ttf
var fontFiles embed.FS

const (
	UI          font.Typeface = "Inter"
	UIAlt       font.Typeface = "IBM Plex Sans"
	Mono        font.Typeface = "JetBrains Mono"
	MonoAlt     font.Typeface = "Source Code Pro"
	DefaultMono               = MonoAlt
	Serif       font.Typeface = "Literata"
	MonoWriter  font.Typeface = "IBM Plex Mono"
	Seti        font.Typeface = "Seti"
)

const (
	TitleBarHeight   unit.Dp = 48
	HeadHeight       unit.Dp = 44
	StripWidth       unit.Dp = 48
	RailGround       unit.Dp = 36
	RailButton       unit.Dp = 40
	ToolHeaderHeight unit.Dp = 32
	RowHeight        unit.Dp = 24
	TabHeight        unit.Dp = 36
	StatusBarHeight  unit.Dp = 26
	DragHandleHit    unit.Dp = 8
	Pad              unit.Dp = 8
	PadSmall         unit.Dp = 4
	Indent           unit.Dp = 16
	Dot              unit.Dp = 8
	DotSmall         unit.Dp = 6
	IconStrip        unit.Dp = 22
	IconToolbar      unit.Dp = 16
	IconInline       unit.Dp = 14
	IconStatus       unit.Dp = 11
	IconChevron      unit.Dp = 12
	MenuWidth        unit.Dp = 220
	MenuRowHeight    unit.Dp = 26
	RoomyRowHeight   unit.Dp = 38
	DialogWidth      unit.Dp = 420
	DiffLineNoWidth  unit.Dp = 44
	DiffGutterWidth  unit.Dp = 22
	DiffFoldHeight   unit.Dp = 18
)

const (
	TextSize         unit.Sp = 13
	TextSizeSmall    unit.Sp = 11
	TextSizeNote     unit.Sp = 12
	TextSizeMono     unit.Sp = 12.5
	TextSizeTitle    unit.Sp = 14
	TextSizePage     unit.Sp = 17
	TextSizeDisplay  unit.Sp = 20
	TextSizeStop     unit.Sp = 24
	TextSizeStopLine unit.Sp = 15
	TextSizeCut      unit.Sp = 44
)

func StatusColor(s core.Status) color.NRGBA {
	if c, ok := statusColors[s]; ok {
		return c
	}
	return TextDim
}

func StatusPulse(s core.Status, level float32) color.NRGBA {
	base := StatusColor(s)
	peak, ok := statusPeaks[s]
	if !ok || level <= 0 {
		return base
	}
	return Mix(base, peak, level)
}

func StatusHollow(s core.Status) bool { return s == core.Idle }

func StatusPaused(s core.Status) bool { return s == core.Interrupted }

func Mix(a, b color.NRGBA, t float32) color.NRGBA {
	t = min(max(t, 0), 1)
	ch := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return color.NRGBA{R: ch(a.R, b.R), G: ch(a.G, b.G), B: ch(a.B, b.B), A: 0xff}
}

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}
}

type Theme struct {
	*material.Theme
	EmojiErr error
}

type Option func(*options)

type options struct {
	systemFonts bool
	emoji       bool
	emojiPx     int
}

func WithSystemFonts() Option { return func(o *options) { o.systemFonts = true } }

func WithEmoji(size unit.Sp) Option {
	return func(o *options) { o.emoji, o.emojiPx = true, emojiPx(size) }
}

func New(opts ...Option) (*Theme, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	faces, err := loadFaces()
	if err != nil {
		return nil, err
	}
	var emojiErr error
	if o.emoji {
		emoji, err := emojiFaces(o.emojiPx)
		if err != nil {
			emojiErr = err
		}
		faces = append(faces, emoji...)
	}
	th := material.NewTheme()
	shaperOpts := []text.ShaperOption{text.WithCollection(faces)}
	if !o.systemFonts {
		shaperOpts = append(shaperOpts, text.NoSystemFonts())
	}
	th.Shaper = text.NewShaper(shaperOpts...)
	th.TextSize = TextSize
	t := &Theme{Theme: th, EmojiErr: emojiErr}
	t.Refresh()
	return t, nil
}

func (t *Theme) Refresh() {
	t.Palette.Bg = Bg
	t.Palette.Fg = Text
	t.Palette.ContrastBg = Accent
	t.Palette.ContrastFg = Text
}

func Faces() ([]font.FontFace, error) { return loadFaces() }

func loadFaces() ([]font.FontFace, error) {
	faces, err := parsedFaces()
	return slices.Clone(faces), err
}

var parsedFaces = sync.OnceValues(parseFaces)

func parseFaces() ([]font.FontFace, error) {
	files := []struct {
		file     string
		typeface font.Typeface
		weight   font.Weight
		style    font.Style
	}{
		{"Inter-Regular.ttf", UI, font.Normal, font.Regular},
		{"Inter-Medium.ttf", UI, font.Medium, font.Regular},
		{"Inter-SemiBold.ttf", UI, font.SemiBold, font.Regular},
		{"Inter-Bold.ttf", UI, font.Bold, font.Regular},
		{"Inter-Italic.ttf", UI, font.Normal, font.Italic},
		{"Inter-MediumItalic.ttf", UI, font.Medium, font.Italic},
		{"Inter-SemiBoldItalic.ttf", UI, font.SemiBold, font.Italic},
		{"Inter-BoldItalic.ttf", UI, font.Bold, font.Italic},
		{"IBMPlexSans-Regular.ttf", UIAlt, font.Normal, font.Regular},
		{"IBMPlexSans-Medium.ttf", UIAlt, font.Medium, font.Regular},
		{"IBMPlexSans-SemiBold.ttf", UIAlt, font.SemiBold, font.Regular},
		{"IBMPlexSans-Bold.ttf", UIAlt, font.Bold, font.Regular},
		{"IBMPlexSans-Italic.ttf", UIAlt, font.Normal, font.Italic},
		{"IBMPlexSans-MediumItalic.ttf", UIAlt, font.Medium, font.Italic},
		{"IBMPlexSans-SemiBoldItalic.ttf", UIAlt, font.SemiBold, font.Italic},
		{"IBMPlexSans-BoldItalic.ttf", UIAlt, font.Bold, font.Italic},
		{"JetBrainsMono-Light.ttf", Mono, font.Light, font.Regular},
		{"JetBrainsMono-Regular.ttf", Mono, font.Normal, font.Regular},
		{"JetBrainsMono-Medium.ttf", Mono, font.Medium, font.Regular},
		{"JetBrainsMono-SemiBold.ttf", Mono, font.SemiBold, font.Regular},
		{"JetBrainsMono-Bold.ttf", Mono, font.Bold, font.Regular},
		{"JetBrainsMono-LightItalic.ttf", Mono, font.Light, font.Italic},
		{"JetBrainsMono-Italic.ttf", Mono, font.Normal, font.Italic},
		{"JetBrainsMono-MediumItalic.ttf", Mono, font.Medium, font.Italic},
		{"JetBrainsMono-SemiBoldItalic.ttf", Mono, font.SemiBold, font.Italic},
		{"JetBrainsMono-BoldItalic.ttf", Mono, font.Bold, font.Italic},
		{"SourceCodePro-Regular.ttf", MonoAlt, font.Normal, font.Regular},
		{"SourceCodePro-Medium.ttf", MonoAlt, font.Medium, font.Regular},
		{"SourceCodePro-Bold.ttf", MonoAlt, font.Bold, font.Regular},
		{"SourceCodePro-It.ttf", MonoAlt, font.Normal, font.Italic},
		{"SourceCodePro-MediumIt.ttf", MonoAlt, font.Medium, font.Italic},
		{"SourceCodePro-BoldIt.ttf", MonoAlt, font.Bold, font.Italic},
		{"Literata-Regular.ttf", Serif, font.Normal, font.Regular},
		{"Literata-Medium.ttf", Serif, font.Medium, font.Regular},
		{"Literata-SemiBold.ttf", Serif, font.SemiBold, font.Regular},
		{"Literata-Bold.ttf", Serif, font.Bold, font.Regular},
		{"Literata-Italic.ttf", Serif, font.Normal, font.Italic},
		{"Literata-MediumItalic.ttf", Serif, font.Medium, font.Italic},
		{"Literata-SemiBoldItalic.ttf", Serif, font.SemiBold, font.Italic},
		{"Literata-BoldItalic.ttf", Serif, font.Bold, font.Italic},
		{"IBMPlexMono-Regular.ttf", MonoWriter, font.Normal, font.Regular},
		{"IBMPlexMono-Medium.ttf", MonoWriter, font.Medium, font.Regular},
		{"IBMPlexMono-SemiBold.ttf", MonoWriter, font.SemiBold, font.Regular},
		{"IBMPlexMono-Italic.ttf", MonoWriter, font.Normal, font.Italic},
		{"IBMPlexMono-MediumItalic.ttf", MonoWriter, font.Medium, font.Italic},
		{"IBMPlexMono-SemiBoldItalic.ttf", MonoWriter, font.SemiBold, font.Italic},
		{"Seti.ttf", Seti, font.Normal, font.Regular},
	}
	parsed := make([][]font.FontFace, len(files))
	errs := make([]error, len(files))
	var wg sync.WaitGroup
	for i, f := range files {
		wg.Go(func() {
			b, err := fontFiles.ReadFile("fonts/" + f.file)
			if err != nil {
				errs[i] = fmt.Errorf("reading font %s: %w", f.file, err)
				return
			}
			faces, err := opentype.ParseCollection(b)
			if err != nil {
				errs[i] = fmt.Errorf("parsing font %s: %w", f.file, err)
				return
			}
			for j := range faces {
				faces[j].Font.Typeface = f.typeface
				faces[j].Font.Weight = f.weight
				faces[j].Font.Style = f.style
			}
			parsed[i] = faces
		})
	}
	instances := make([][]font.FontFace, len(variableMono))
	instanceErrs := make([]error, len(variableMono))
	for i, v := range variableMono {
		wg.Go(func() {
			b, err := fontFiles.ReadFile("fonts/" + v.file)
			if err == nil {
				instances[i], err = instanceFaces(b, v.family, v.style, v.minW, v.maxW)
			}
			if err != nil {
				instanceErrs[i] = fmt.Errorf("variable font %s: %w", v.file, err)
			}
		})
	}
	wg.Wait()
	if err := errors.Join(append(errs, instanceErrs...)...); err != nil {
		return nil, err
	}
	return slices.Concat(append(parsed, instances...)...), nil
}

var UIFamilies = []font.Typeface{UI, UIAlt}

func UIFamily(family string) font.Typeface {
	for _, tf := range UIFamilies {
		if string(tf) == family {
			return tf
		}
	}
	return UI
}

var currentUI = UI

func Digits(f font.Font) font.Font {
	f.TabularDigits = true
	return f
}

func CurrentUI() font.Typeface { return currentUI }

func SetUI(tf font.Typeface) {
	currentUI = tf
	FontUI = font.Font{Typeface: withFallbacks(tf)}
	FontUIMedium = font.Font{Typeface: withFallbacks(tf), Weight: font.Medium}
	FontUIBold = font.Font{Typeface: withFallbacks(tf), Weight: font.SemiBold}
}

func Face(tf font.Typeface) font.Font { return font.Font{Typeface: withFallbacks(tf)} }

var MonoFamilies = []font.Typeface{DefaultMono, Mono}

type MonoWeight struct {
	Name         string
	Normal, Bold font.Weight
}

var MonoWeights = []MonoWeight{
	{Name: "Light", Normal: font.Light, Bold: font.SemiBold},
	{Name: "Regular", Normal: font.Normal, Bold: font.Bold},
	{Name: "Medium", Normal: font.Medium, Bold: font.Bold},
}

const DefaultEditorWeight = "Regular"

const DefaultMonoWeight = "Regular"

func MonoFamily(family string) font.Typeface {
	for _, tf := range MonoFamilies {
		if string(tf) == family {
			return tf
		}
	}
	return DefaultMono
}

func MonoFont(family, weight string, bold bool) font.Font {
	f := font.Font{Typeface: withFallbacks(MonoFamily(family))}
	w := monoWeight(weight)
	f.Weight = w.Normal
	if bold {
		f.Weight = w.Bold
	}
	return f
}

func IsMono(f font.Font) bool {
	for _, tf := range [...]font.Typeface{Mono, MonoAlt, MonoWriter} {
		if strings.HasPrefix(string(f.Typeface), string(tf)) {
			return true
		}
	}
	return false
}

func monoWeight(name string) MonoWeight {
	var def MonoWeight
	for _, w := range MonoWeights {
		if w.Name == name {
			return w
		}
		if w.Name == DefaultMonoWeight {
			def = w
		}
	}
	return def
}

var (
	FontUI       = font.Font{Typeface: withFallbacks(UI)}
	FontUIMedium = font.Font{Typeface: withFallbacks(UI), Weight: font.Medium}
	FontUIBold   = font.Font{Typeface: withFallbacks(UI), Weight: font.SemiBold}
	FontMono     = font.Font{Typeface: withFallbacks(Mono)}
	FontSeti     = font.Font{Typeface: Seti}
	FontMonoBold = font.Font{Typeface: withFallbacks(Mono), Weight: font.Bold}
	FontMonoName = FontMono
)
