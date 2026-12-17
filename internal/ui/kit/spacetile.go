package kit

import (
	"image"
	"image/color"
	"math"
	"sort"
	"strings"
	"sync"
	"unicode"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/phosphor"
	"github.com/ThreeDotsLabs/bento/internal/spaceicon"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const SpaceTileSide unit.Dp = 16

var spaceTileColours = []color.NRGBA{
	tileRGB(0x2c71c7),
	tileRGB(0x3845a5),
	tileRGB(0x762b88),
	tileRGB(0xb74a98),
	tileRGB(0xbf3d58),
	tileRGB(0xc06b21),
	tileRGB(0x7e5d34),
	tileRGB(0x00788b),
	tileRGB(0x1b8d7c),
	tileRGB(0x2b6e3e),
}

var SpaceTileColourNames = []string{"blue", "indigo", "purple", "magenta", "pink", "orange", "brown", "teal", "mint", "forest"}

func SpaceTileColourNamed(word string) (color.NRGBA, bool) {
	for i, n := range SpaceTileColourNames {
		if n == word {
			return spaceTileColours[i], true
		}
	}
	return color.NRGBA{}, false
}

func SpaceTileColourName(c color.NRGBA) string {
	for i, x := range spaceTileColours {
		if x == c {
			return SpaceTileColourNames[i]
		}
	}
	return ""
}

var spaceWordColours = func() map[string]color.NRGBA {
	m := map[string]color.NRGBA{}
	add := func(c uint32, words ...string) {
		for _, w := range words {
			m[w] = tileRGB(c)
		}
	}
	add(0x1c8cab, "go", "golang")
	add(0x2f5c85, "sql", "postgres", "postgresql", "pg")
	add(0x1f6878, "mysql")
	add(0x236fae, "sqlite", "bolt")
	add(0xbf3d58, "redis", "redisstream")
	add(0xc97f14, "aws")
	add(0x3a72cf, "gcp", "google", "googlecloud", "firestore", "firebase")
	add(0x2a7ccb, "azure")
	add(0x2a7ccb, "docker")
	add(0x3160c4, "k8s", "kubernetes", "helm")
	add(0x34699c, "python", "py", "django")
	add(0xc9581c, "rust", "rs")
	add(0x2b6e3e, "node", "nodejs", "vue")
	add(0xc06b21, "js", "javascript")
	add(0x2f69b0, "ts", "typescript")
	add(0x2a8dbd, "react", "nextjs", "next")
	add(0xc9581c, "swift", "ios")
	add(0x762b88, "kotlin", "android")
	add(0xc97f14, "java")
	add(0xbf3d58, "ruby", "rails")
	add(0x3160c4, "php", "laravel")
	add(0x762b88, "elixir", "phoenix")
	add(0x762b88, "terraform", "tf")
	add(0x2a8dbd, "nats")
	add(0xc9581c, "amqp", "rabbitmq")
	add(0x00788b, "http", "api", "grpc")
	add(0x2494bf, "home", "assistant", "ha")
	add(0xbd674b, "claude", "ai", "llm", "agent", "agento", "bento")
	add(0x7e5d34, "docs", "notes", "blog", "wiki")
	add(0x762b88, "web", "site", "page", "www", "landing")
	add(0x3845a5, "infra", "ops", "deploy", "ci")
	add(0x1b8d7c, "cli", "tools", "scripts")
	return m
}()

func tileRGB(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}
}

func SpaceTileColour(name string) color.NRGBA { return SpaceTileColourIn(name, nil) }

func SpaceTileColourIn(name string, shared map[string]bool) color.NRGBA {
	words := tileWords(name, shared)
	for _, w := range words {
		if c, ok := spaceWordColours[w]; ok {
			return c
		}
	}
	family := name
	if len(words) > 0 {
		family = words[0]
	}
	h := uint32(2166136261)
	for _, r := range family {
		h ^= uint32(r)
		h *= 16777619
	}
	return spaceTileColours[h%uint32(len(spaceTileColours))]
}

func tileWords(name string, shared map[string]bool) []string {
	words := spaceWords(name)
	if len(shared) == 0 {
		return words
	}
	kept := make([]string, 0, len(words))
	for _, w := range words {
		if !shared[w] {
			kept = append(kept, w)
		}
	}
	if len(kept) == 0 {
		return words
	}
	return kept
}

func SpaceConventions(names []string) map[string]bool {
	if len(names) < 3 {
		return nil
	}
	count := map[string]int{}
	for _, n := range names {
		seen := map[string]bool{}
		for _, w := range spaceWords(n) {
			if !seen[w] {
				seen[w] = true
				count[w]++
			}
		}
	}
	var shared map[string]bool
	for w, c := range count {
		if c >= 3 && c*4 >= len(names)*3 {
			if shared == nil {
				shared = map[string]bool{}
			}
			shared[w] = true
		}
	}
	return shared
}

func spaceWords(name string) []string {
	return strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !isWordRune(r) })
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func SpaceTileLetters(name string) string { return SpaceTileLettersIn(name, nil) }

func SpaceTileLettersIn(name string, shared map[string]bool) string {
	words := tileWords(name, shared)
	if len(words) == 0 {
		return "·"
	}
	out := []rune{[]rune(words[0])[0]}
	if len(words) > 1 {
		out = append(out, []rune(words[1])[0])
	}
	for i, r := range out {
		out[i] = unicode.ToUpper(r)
	}
	return string(out)
}

type spaceNames struct {
	hash   uint64
	shared map[string]bool
	look   map[string]SpaceLook
}

type SpaceLook struct {
	Icon      string
	Colour    color.NRGBA
	HasColour bool
}

func ResolveSpaceLook(name, icon, colour string, names []string) SpaceLook {
	var l SpaceLook
	switch icon {
	case "", spaceicon.Auto:
		l.Icon = spaceicon.Guess(name, names)
	case spaceicon.Letters:
	default:
		if _, ok := phosphor.Lookup(icon); ok {
			l.Icon = icon
		}
	}
	l.Colour, l.HasColour = SpaceTileColourNamed(colour)
	return l
}

func (u *Kit) NoteSpaces(spaces []core.Space) {
	h := uint64(14695981039346656037)
	mix := func(s string) {
		for i := 0; i < len(s); i++ {
			h ^= uint64(s[i])
			h *= 1099511628211
		}
		h ^= 0xff
		h *= 1099511628211
	}
	for i := range spaces {
		mix(spaces[i].Name)
		mix(spaces[i].Icon)
		mix(spaces[i].Colour)
	}
	if h == u.spaceNames.hash {
		return
	}
	names := make([]string, len(spaces))
	for i := range spaces {
		names[i] = spaces[i].Name
	}
	look := make(map[string]SpaceLook, len(spaces))
	for _, sp := range spaces {
		look[sp.Name] = ResolveSpaceLook(sp.Name, sp.Icon, sp.Colour, names)
	}
	u.spaceNames = spaceNames{hash: h, shared: SpaceConventions(names), look: look}
}

func (u *Kit) SpaceLookOf(name string) SpaceLook { return u.spaceNames.look[name] }

func (u *Kit) SpaceTile(gtx layout.Context, name string) layout.Dimensions {
	return u.SpaceTileAt(gtx, name, SpaceTileSide)
}

const spaceTileGlow = 6

var tileGlows sync.Map

func spaceTileGlowOp(side int) paint.ImageOp {
	if v, ok := tileGlows.Load(side); ok {
		return v.(paint.ImageOp)
	}
	img := image.NewNRGBA(image.Rect(0, 0, side, side))
	cx, rx, ry := float64(side)/2, 0.84*float64(side), 0.49*float64(side)
	for y := range side {
		for x := range side {
			d := math.Hypot((float64(x)+0.5-cx)/rx, (float64(y)+0.5)/ry)
			if d >= 1 {
				continue
			}
			n := min(int((1-d)*spaceTileGlow)+1, spaceTileGlow)
			a := 1 - math.Pow(1-7.0/255, float64(n))
			img.SetNRGBA(x, y, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: uint8(a*255 + 0.5)})
		}
	}
	op := paint.NewImageOp(img)
	tileGlows.Store(side, op)
	return op
}

func (u *Kit) SpaceTileAt(gtx layout.Context, name string, sideDp unit.Dp) layout.Dimensions {
	return u.SpaceTileLook(gtx, name, sideDp, u.spaceNames.look[name])
}

func (u *Kit) SpaceTileLook(gtx layout.Context, name string, sideDp unit.Dp, look SpaceLook) layout.Dimensions {
	side := gtx.Dp(sideDp)
	sz := image.Pt(side, side)
	scale := float32(sideDp) / float32(SpaceTileSide)
	base := SpaceTileColourIn(name, u.spaceNames.shared)
	if look.HasColour {
		base = look.Colour
	}
	white := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	tile := clip.UniformRRect(image.Rectangle{Max: sz}, gtx.Dp(unit.Dp(4.2*scale))).Push(gtx.Ops)
	paint.LinearGradientOp{
		Stop1: f32.Pt(0, 0), Color1: theme.Mix(base, white, 0.05),
		Stop2: f32.Pt(0, float32(side)), Color2: base,
	}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	glow := spaceTileGlowOp(side)
	glow.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	edge := max(1, gtx.Dp(0.75))
	paint.FillShape(gtx.Ops, color.NRGBA{A: 0x38}, clip.Rect{Min: image.Pt(0, side-edge), Max: sz}.Op())
	tile.Pop()

	if ic := spaceGlyph(look.Icon); ic != nil {
		at := int(float32(side)*(1-0.8)/2 + 0.5)
		box := side - 2*at
		off := op.Offset(image.Pt(at, at)).Push(gtx.Ops)
		igtx := gtx
		igtx.Constraints = layout.Exact(image.Pt(box, box))
		DrawIcon(igtx, ic, white)
		off.Pop()
		return layout.Dimensions{Size: sz, Baseline: side - ((side+1)/2 + CapMiddle(gtx, unit.Sp(10*scale)))}
	}

	letters := SpaceTileLettersIn(name, u.spaceNames.shared)
	size := unit.Sp(10 * scale)
	if len([]rune(letters)) > 1 {
		size = unit.Sp(8 * scale)
	}
	l := u.Label(theme.FontUIBold, size, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}, letters)
	lg := gtx
	lg.Constraints = layout.Constraints{Max: image.Pt(side*2, side)}
	m := op.Record(gtx.Ops)
	d := l.Layout(lg)
	call := m.Stop()
	baseline := (side+1)/2 + CapMiddle(gtx, size)
	at := image.Pt((side-d.Size.X+1)/2, baseline-(d.Size.Y-d.Baseline))
	off := op.Offset(at).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
	return layout.Dimensions{Size: sz, Baseline: side - baseline}
}

var SpaceGlyphData func(path string) []byte

var spaceGlyphs sync.Map

func SpaceGlyph(name string) *widget.Icon { return spaceGlyph(name) }

func (u *Kit) SpaceTileColourOf(name string) color.NRGBA {
	if l := u.spaceNames.look[name]; l.HasColour {
		return l.Colour
	}
	return SpaceTileColourIn(name, u.spaceNames.shared)
}

func (u *Kit) SpaceTileAutoColour(name string) color.NRGBA {
	return SpaceTileColourIn(name, u.spaceNames.shared)
}

func (u *Kit) SpaceNamesNoted() []string {
	out := make([]string, 0, len(u.spaceNames.look))
	for n := range u.spaceNames.look {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func spaceGlyph(name string) *widget.Icon {
	if name == "" || SpaceGlyphData == nil {
		return nil
	}
	if ic, ok := spaceGlyphs.Load(name); ok {
		return ic.(*widget.Icon)
	}
	p, ok := phosphor.Lookup(name)
	if !ok {
		return nil
	}
	ic, err := widget.NewIcon(SpaceGlyphData(p.Path))
	if err != nil {
		ic = nil
	}
	spaceGlyphs.Store(name, ic)
	return ic
}
