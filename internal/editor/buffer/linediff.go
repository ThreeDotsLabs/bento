package buffer

type hunk struct{ a0, a1, b0, b1 int }

func diffLines(a, b []string, maxD int) ([]hunk, bool) {
	d := differ{a: a, b: b}
	if !d.run(0, len(a), 0, len(b), maxD) {
		return nil, false
	}
	return d.hunks, true
}

type differ struct {
	a, b   []string
	hunks  []hunk
	vf, vb []int
}

func (d *differ) run(a0, a1, b0, b1, limit int) bool {
	for a0 < a1 && b0 < b1 && d.a[a0] == d.b[b0] {
		a0++
		b0++
	}
	for a0 < a1 && b0 < b1 && d.a[a1-1] == d.b[b1-1] {
		a1--
		b1--
	}
	if a0 == a1 || b0 == b1 {
		if a0 < a1 || b0 < b1 {
			d.add(hunk{a0, a1, b0, b1})
		}
		return true
	}
	x, y, u, v, ok := d.midSnake(a0, a1, b0, b1, limit)
	if !ok {
		return false
	}
	d.run(a0, x, b0, y, -1)
	d.run(u, a1, v, b1, -1)
	return true
}

func (d *differ) add(h hunk) {
	if n := len(d.hunks); n > 0 && d.hunks[n-1].a1 == h.a0 && d.hunks[n-1].b1 == h.b0 {
		d.hunks[n-1].a1, d.hunks[n-1].b1 = h.a1, h.b1
		return
	}
	d.hunks = append(d.hunks, h)
}

func (d *differ) midSnake(a0, a1, b0, b1, limit int) (x0, y0, x1, y1 int, ok bool) {
	n, m := a1-a0, b1-b0
	delta := n - m
	odd := delta&1 != 0
	most := (n + m + 1) / 2
	off := most + 1
	size := 2*most + 3
	if cap(d.vf) < size {
		d.vf, d.vb = make([]int, size), make([]int, size)
	}
	vf, vb := d.vf[:size], d.vb[:size]
	vf[off+1], vb[off+1] = 0, 0
	for step := 0; step <= most; step++ {
		if limit >= 0 && 2*step-1 > limit {
			return 0, 0, 0, 0, false
		}
		for k := -step; k <= step; k += 2 {
			var x int
			if k == -step || (k != step && vf[off+k-1] < vf[off+k+1]) {
				x = vf[off+k+1]
			} else {
				x = vf[off+k-1] + 1
			}
			y := x - k
			sx, sy := x, y
			for x < n && y < m && y >= 0 && d.a[a0+x] == d.b[b0+y] {
				x++
				y++
			}
			vf[off+k] = x
			if c := delta - k; odd && c >= -(step-1) && c <= step-1 && x+vb[off+c] >= n {
				return a0 + sx, b0 + sy, a0 + x, b0 + y, true
			}
		}
		for c := -step; c <= step; c += 2 {
			var x int
			if c == -step || (c != step && vb[off+c-1] < vb[off+c+1]) {
				x = vb[off+c+1]
			} else {
				x = vb[off+c-1] + 1
			}
			y := x - c
			sx, sy := x, y
			for x < n && y < m && y >= 0 && d.a[a1-1-x] == d.b[b1-1-y] {
				x++
				y++
			}
			vb[off+c] = x
			if k := delta - c; !odd && k >= -step && k <= step && x+vf[off+k] >= n {
				return a1 - x, b1 - y, a1 - sx, b1 - sy, true
			}
		}
	}
	return 0, 0, 0, 0, false
}
