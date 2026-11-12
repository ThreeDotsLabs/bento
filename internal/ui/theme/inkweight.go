package theme

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"sync"

	"gioui.org/font"
	fontapi "github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

var variableMono = []struct {
	file       string
	family     font.Typeface
	style      font.Style
	minW, maxW int
}{
	{"JetBrainsMono-VF.ttf", Mono, font.Regular, 100, 800},
	{"JetBrainsMono-Italic-VF.ttf", Mono, font.Italic, 100, 800},
	{"SourceCodePro-VF.ttf", MonoAlt, font.Regular, 200, 900},
	{"SourceCodePro-Italic-VF.ttf", MonoAlt, font.Italic, 200, 900},
}

func stepOf(style font.Style) int {
	if style == font.Italic {
		return 50
	}
	return 10
}

func instanceName(family font.Typeface, wght int) font.Typeface {
	return font.Typeface(fmt.Sprintf("%s@%d", family, wght))
}

type instanceFace struct {
	ft     *fontapi.Font
	coords []fontapi.VarCoord
}

func (f instanceFace) Face() *fontapi.Face {
	face := fontapi.NewFace(f.ft)
	face.SetCoords(f.coords)
	return face
}

func instanceFaces(b []byte, family font.Typeface, style font.Style, minW, maxW int) ([]font.FontFace, error) {
	ld, err := ot.NewLoader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	ft, err := fontapi.NewFont(ld)
	if err != nil {
		return nil, err
	}
	var out []font.FontFace
	for w := minW; w <= maxW; w += stepOf(style) {
		own := *ft
		out = append(out, font.FontFace{
			Font: font.Font{Typeface: instanceName(family, w), Style: style},
			Face: instanceFace{ft: &own, coords: ft.NormalizeVariations([]float32{float32(w)})},
		})
	}
	return out, nil
}

type inkTable struct {
	weights, sizes []int
	dark, light    inkGround
}

type inkGround struct{ srgb, linear [][]float64 }

func (t *inkTable) at(tab [][]float64, wght, px float64) float64 {
	i, fi := between(t.sizes, px)
	j, fj := between(t.weights, wght)
	row := func(r []float64) float64 { return r[j] + (r[j+1]-r[j])*fj }
	return row(tab[i]) + (row(tab[i+1])-row(tab[i]))*fi
}

func between(xs []int, v float64) (int, float64) {
	last := len(xs) - 2
	for i := 0; i <= last; i++ {
		if v <= float64(xs[i+1]) || i == last {
			f := (v - float64(xs[i])) / float64(xs[i+1]-xs[i])
			return i, min(max(f, 0), 1)
		}
	}
	return 0, 0
}

const (
	MinThickness = core.MinTerminalThickness
	MaxThickness = core.MaxTerminalThickness
)

func thicknessScale(thickness int) float64 {
	return math.Pow(1.1, float64(min(max(thickness, MinThickness), MaxThickness)))
}

func InkWeight(family font.Typeface, style font.Style, w font.Weight, ppem int, dark bool, thickness int) (wght int, ok bool) {
	t, ok := inkTables[family]
	if !ok {
		return 0, false
	}
	g := &t.light
	if dark {
		g = &t.dark
	}
	lo, hi := float64(t.weights[0]), float64(t.weights[len(t.weights)-1])
	asked := min(max(float64(400+int(w)), lo), hi)
	px := float64(ppem)
	want := t.at(g.srgb, asked, px) * thicknessScale(thickness)
	for range 24 {
		mid := (lo + hi) / 2
		if t.at(g.linear, mid, px) < want {
			lo = mid
		} else {
			hi = mid
		}
	}
	first, step := float64(t.weights[0]), float64(stepOf(style))
	return int(first + math.Round(((lo+hi)/2-first)/step)*step), true
}

type inkKey struct {
	family    font.Typeface
	style     font.Style
	weight    font.Weight
	ppem      int
	dark      bool
	thickness int
}

var inkFonts = struct {
	sync.Mutex
	m map[inkKey]font.Typeface
}{m: map[inkKey]font.Typeface{}}

func InkFont(f font.Font, ppem int, dark bool, thickness int) font.Font {
	family, _, _ := strings.Cut(string(f.Typeface), ",")
	key := inkKey{family: font.Typeface(family), style: f.Style, weight: f.Weight, ppem: ppem, dark: dark, thickness: thickness}
	inkFonts.Lock()
	tf, ok := inkFonts.m[key]
	inkFonts.Unlock()
	if !ok {
		wght, found := InkWeight(key.family, f.Style, f.Weight, ppem, dark, thickness)
		if !found {
			return f
		}
		tf = withFallbacks(instanceName(key.family, wght))
		inkFonts.Lock()
		inkFonts.m[key] = tf
		inkFonts.Unlock()
	}
	f.Typeface, f.Weight = tf, font.Normal
	return f
}
