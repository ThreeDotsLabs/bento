package theme

import (
	"math"
	"strings"
	"unicode"

	"gioui.org/font"
	gtfont "github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"golang.org/x/image/math/fixed"
)

type Stems struct {
	tables map[stemsKey]*StemTable
}

type stemsKey struct {
	font font.Font
	ppem fixed.Int26_6
}

type StemTable struct {
	face  *gtfont.Face
	scale float32
	ascii [unicode.MaxASCII + 1]fixed.Int26_6
	known [unicode.MaxASCII + 1]bool
	rest  map[rune]fixed.Int26_6
}

func (s *Stems) For(f font.Font, ppem fixed.Int26_6) *StemTable {
	key := stemsKey{f, ppem}
	if t, ok := s.tables[key]; ok {
		return t
	}
	t := &StemTable{}
	if face := bundledFace(f); face != nil {
		t.face, t.scale = face, float32(ppem)/64/float32(face.Upem())
	}
	if s.tables == nil {
		s.tables = make(map[stemsKey]*StemTable)
	}
	s.tables[key] = t
	return t
}

func (t *StemTable) Shift(r rune) fixed.Int26_6 {
	if t == nil || t.face == nil {
		return 0
	}
	if r <= unicode.MaxASCII {
		if !t.known[r] {
			t.ascii[r], t.known[r] = t.shift(r), true
		}
		return t.ascii[r]
	}
	shift, ok := t.rest[r]
	if !ok {
		shift = t.shift(r)
		if t.rest == nil {
			t.rest = make(map[rune]fixed.Int26_6)
		}
		t.rest[r] = shift
	}
	return shift
}

func (t *StemTable) shift(r rune) fixed.Int26_6 {
	if !stemSnapped(r) {
		return 0
	}
	var sin, cos float64
	for _, e := range stemEdges(t.face, r) {
		at := 2 * math.Pi * float64(e.x*t.scale)
		sin += float64(e.length) * math.Sin(at)
		cos += float64(e.length) * math.Cos(at)
	}
	if sin == 0 && cos == 0 {
		return 0
	}
	return fixed.Int26_6(math.Round(-math.Atan2(sin, cos) / (2 * math.Pi) * 64))
}

func stemSnapped(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

type stemEdge struct{ x, length float32 }

func stemEdges(face *gtfont.Face, r rune) []stemEdge {
	gid, ok := face.NominalGlyph(r)
	if !ok {
		return nil
	}
	outline, ok := face.GlyphData(gid).(gtfont.GlyphOutline)
	if !ok {
		return nil
	}
	upem := float32(face.Upem())
	lean, tall := upem*0.002, upem*0.15
	var edges []stemEdge
	var at, start opentype.SegmentPoint
	line := func(to opentype.SegmentPoint) {
		dx, dy := to.X-at.X, to.Y-at.Y
		if max(dx, -dx) <= lean && max(dy, -dy) >= tall {
			edges = append(edges, stemEdge{x: (at.X + to.X) / 2, length: max(dy, -dy)})
		}
	}
	for _, seg := range outline.Segments {
		switch seg.Op {
		case opentype.SegmentOpMoveTo:
			line(start)
			at, start = seg.Args[0], seg.Args[0]
		case opentype.SegmentOpLineTo:
			line(seg.Args[0])
			at = seg.Args[0]
		case opentype.SegmentOpQuadTo:
			at = seg.Args[1]
		case opentype.SegmentOpCubeTo:
			at = seg.Args[2]
		}
	}
	line(start)
	return edges
}

func bundledFace(f font.Font) *gtfont.Face {
	faces, err := parsedFaces()
	if err != nil {
		return nil
	}
	family, _, _ := strings.Cut(string(f.Typeface), ",")
	family = strings.TrimSpace(family)
	var best font.Face
	bestOff := math.MaxInt
	for _, ff := range faces {
		if string(ff.Font.Typeface) != family || ff.Font.Style != f.Style {
			continue
		}
		if off := abs(int(ff.Font.Weight) - int(f.Weight)); off < bestOff {
			best, bestOff = ff.Face, off
		}
	}
	if best == nil {
		return nil
	}
	return best.Face()
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
