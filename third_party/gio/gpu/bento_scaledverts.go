// SPDX-License-Identifier: Unlicense OR MIT

package gpu

// bento (third_party/gio/BENTO.md, A shape under a moving scale): a
// path drawn under a transform that changes in every frame (a camera
// zooming or panning over the view) was decoded, stroked and split into
// quads again in every frame, as its key holds the transform. Under a
// scale with no shear or rotation, and any offset, the quads split in
// the path's own coordinates are the quads split after the transform,
// moved: the split points (where x or y turns) don't move under a
// positive scale. So a shape seen under a second transform keeps its
// quads as built under none, and each next transform only multiplies
// them.

import (
	"encoding/binary"
	"math"
	"unsafe"

	"gioui.org/internal/f32"
)

// baseVerts are a shape's vertices built under no transform, read as
// floats, or only the mark that it was built once (verts nil), so a
// shape drawn under one transform alone, at rest, costs no second build.
type baseVerts struct {
	verts  []float32
	bounds f32.Rectangle
	used   bool
}

// baseKey is k without its transform.
func baseKey(k opKey) opKey {
	k.sx, k.hx, k.hy, k.sy, k.ox, k.oy = 0, 0, 0, 0, 0, 0
	return k
}

// scaleOnly says t only scales, by positive factors, and moves.
func scaleOnly(t f32.Affine2D) bool {
	sx, hx, _, hy, sy, _ := t.Elems()
	return hx == 0 && hy == 0 && sx > 0 && sy > 0
}

// shapeVerts are the vertices of a path's data under tr, from the
// shape's quads under no transform when it was built before under
// another one.
func (d *drawOps) shapeVerts(key opKey, pathData []byte, tr f32.Affine2D) ([]byte, f32.Rectangle) {
	outline, width := key.outline, key.strokeWidth
	if !scaleOnly(tr) || key.shape != shapePath {
		return d.buildVerts(pathData, tr, outline, width)
	}
	if d.bases == nil {
		d.bases = map[opKey]*baseVerts{}
	}
	bk := baseKey(key)
	b := d.bases[bk]
	if b == nil {
		d.bases[bk] = &baseVerts{used: true}
		return d.buildVerts(pathData, tr, outline, width)
	}
	b.used = true
	if b.verts == nil {
		start := len(d.vertCache)
		verts, bounds := d.buildVerts(pathData, f32.AffineId(), outline, width)
		b.verts, b.bounds = make([]float32, len(verts)/4), bounds
		for i := range b.verts {
			b.verts[i] = math.Float32frombits(binary.LittleEndian.Uint32(verts[4*i:]))
		}
		d.vertCache = d.vertCache[:start]
	}
	out := d.writeVertCache(4 * len(b.verts))
	return out, scaleVerts(out, b.verts, b.bounds, tr)
}

// scaleVerts writes src under tr, a scale and an offset, to dst, and
// gives the bounds under it. A vertex is its corner, the most y of its
// contour, then three points (vertex).
func scaleVerts(dst []byte, src []float32, bounds f32.Rectangle, tr f32.Affine2D) f32.Rectangle {
	sx, _, ox, _, sy, oy := tr.Elems()
	const n = vertStride / 4
	_ = [1]struct{}{}[unsafe.Sizeof(vertex{})-vertStride] // vertex is n floats
	bo := binary.LittleEndian
	for i := 0; i+n <= len(src); i += n {
		v, o := src[i:i+n:i+n], dst[4*i:4*i+vertStride:4*i+vertStride]
		bo.PutUint32(o[0:], math.Float32bits(v[0]))
		bo.PutUint32(o[4:], math.Float32bits(v[1]*sy+oy))
		bo.PutUint32(o[8:], math.Float32bits(v[2]*sx+ox))
		bo.PutUint32(o[12:], math.Float32bits(v[3]*sy+oy))
		bo.PutUint32(o[16:], math.Float32bits(v[4]*sx+ox))
		bo.PutUint32(o[20:], math.Float32bits(v[5]*sy+oy))
		bo.PutUint32(o[24:], math.Float32bits(v[6]*sx+ox))
		bo.PutUint32(o[28:], math.Float32bits(v[7]*sy+oy))
	}
	return f32.Rectangle{
		Min: f32.Pt(bounds.Min.X*sx+ox, bounds.Min.Y*sy+oy),
		Max: f32.Pt(bounds.Max.X*sx+ox, bounds.Max.Y*sy+oy),
	}
}

// frameBases lets go of the shapes the last frame didn't draw under a
// new transform.
func (d *drawOps) frameBases() {
	for k, b := range d.bases {
		if !b.used {
			delete(d.bases, k)
			continue
		}
		b.used = false
	}
}
