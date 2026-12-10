// SPDX-License-Identifier: Unlicense OR MIT

package gpu

import (
	"image"

	"gioui.org/gpu/internal/driver"
	"gioui.org/internal/f32"
)

// bento: a path's stencil is kept between frames (BENTO.md, Kept
// stencils). Upstream clears its stencil atlas and stencils every path
// of a frame again: a list's text, a path a label, was stenciled anew in
// every frame it scrolled, the same shapes moved by whole pixels. A
// path's stencil depends only on its shape (opKey, which holds the
// fraction of a pixel it is drawn at), its clip's size and where in
// that clip it lies, so a path that only moved keeps the stencil it had.
//
// Kept stencils live on pages of their own, apart from the frame's
// atlas, so that they outlast it. A page is never packed again until all
// pages are emptied: when they are full, everything kept goes at the
// start of the next frame, which stencils all it draws as upstream does.

const (
	// keptBase is added to a kept page's index in a placement:
	// stenciler.cover tells the pages from the frame's atlas by it.
	keptBase = 1 << 20
	// keptSide is a kept page's side; a path whose clip is larger is
	// stenciled in the frame's atlas every frame.
	keptSide = 2048
	// keptPages bounds the pages: with a float texture of 2048² each.
	keptPages = 4
)

// KeptStencilsOff stencils every path in every frame, as upstream does:
// for a test that compares the two.
var KeptStencilsOff bool

// keptKey is everything a stencil is made from.
type keptKey struct {
	path opKey
	size image.Point
	// at is the path's offset from its clip's corner.
	at f32.Point
}

// keptStencils are the stencils kept between frames.
type keptStencils struct {
	packer packer
	at     map[keptKey]placement
	// todo are this frame's paths with a new place on a page, to
	// stencil there.
	todo []*pathOp
	// full says a path found no room this frame: the pages are emptied
	// at the start of the next.
	full bool
	// cleared says which pages hold nothing stale (emptied on their
	// first pass after a reset).
	cleared []bool
	// Hits and misses of the last frame, for its times.
	hits, misses int
}

func newKeptStencils() keptStencils {
	k := keptStencils{at: map[keptKey]placement{}}
	k.packer.maxDims = image.Pt(keptSide, keptSide)
	return k
}

// begin starts a frame: the pages are emptied when the last one found
// them full.
func (k *keptStencils) begin() {
	k.todo = k.todo[:0]
	k.hits, k.misses = 0, 0
	if !k.full {
		return
	}
	k.full = false
	k.packer.clear()
	clear(k.at)
	clear(k.cleared)
}

// place is where p's stencil is on a kept page, stenciled this frame or
// before; ok is false for a path stenciled in the frame's atlas.
func (k *keptStencils) place(p *pathOp) (placement, bool) {
	size := p.clip.Size()
	if KeptStencilsOff || k.full || size.X > keptSide || size.Y > keptSide {
		return placement{}, false
	}
	key := keptKey{path: p.pathKey, size: size, at: p.off.Sub(f32.Pt(float32(p.clip.Min.X), float32(p.clip.Min.Y)))}
	if pl, ok := k.at[key]; ok {
		k.hits++
		return placement{Idx: keptBase + pl.Idx, Pos: pl.Pos}, true
	}
	pl, ok := k.packer.add(size)
	if !ok || pl.Idx >= keptPages {
		k.full = true
		return placement{}, false
	}
	k.at[key] = pl
	k.misses++
	k.todo = append(k.todo, p)
	return placement{Idx: keptBase + pl.Idx, Pos: pl.Pos}, true
}

// stencil draws this frame's new kept stencils on their pages.
func (k *keptStencils) stencil(r *renderer, pathCache *opCache) {
	if len(k.todo) == 0 {
		return
	}
	s := r.pather.stenciler
	sizes := make([]image.Point, len(k.packer.sizes))
	for i := range sizes {
		sizes[i] = image.Pt(keptSide, keptSide)
	}
	s.kept.resize(r.ctx, driver.TextureFormatFloat, sizes)
	for len(k.cleared) < len(sizes) {
		k.cleared = append(k.cleared, false)
	}
	page := -1
	for _, p := range k.todo {
		idx := p.place.Idx - keptBase
		if idx != page {
			if page != -1 {
				r.ctx.EndRenderPass()
			}
			page = idx
			load := driver.LoadDesc{Action: driver.LoadActionKeep}
			if !k.cleared[idx] {
				load.Action = driver.LoadActionClear
				k.cleared[idx] = true
			}
			r.ctx.BeginRenderPass(s.kept.fbos[idx].tex, load)
			r.ctx.BindPipeline(s.pipeline.pipeline.pipeline)
			r.ctx.BindIndexBuffer(s.indexBuf)
		}
		v, _ := pathCache.get(p.pathKey)
		s.stencilPath(p.clip, p.off, p.place.Pos, v.data)
	}
	if page != -1 {
		r.ctx.EndRenderPass()
	}
}
