// SPDX-License-Identifier: Unlicense OR MIT

package metal

// bento (third_party/gio/BENTO.md): the GPU buffers of shapes a frame
// no longer draws are kept for the shapes of the next frames. Making a
// Metal buffer and freeing one were 10% and 20% of bento's CPU, on the
// main thread, while agents wrote to terminals: every new line of output
// is a new shape, and the line that scrolled away frees one.

// poolMax is the most bytes of buffers kept unused.
const poolMax = 32 << 20

// pooledMin is the smallest buffer kept: smaller ones live in Go memory
// (NewBuffer) and cost Metal nothing.
const pooledMin = 4096

// bufferPool keeps buffers by size class until one of the class is
// asked for.
type bufferPool[T any] struct {
	free  map[int][]T
	bytes int
}

// sizeClass is the size a buffer of n bytes is made in: n rounded up to
// a quarter of the power of two below it, so a kept buffer serves the
// sizes near its own and wastes at most a quarter.
func sizeClass(n int) int {
	pow := 1
	for pow*2 <= n {
		pow *= 2
	}
	step := max(pow/4, 1)
	return (n + step - 1) / step * step
}

// take gives a kept buffer of class, if there is one.
func (p *bufferPool[T]) take(class int) (T, bool) {
	l := p.free[class]
	if len(l) == 0 {
		var zero T
		return zero, false
	}
	b := l[len(l)-1]
	var zero T
	l[len(l)-1] = zero
	p.free[class] = l[:len(l)-1]
	p.bytes -= class
	return b, true
}

// put keeps b, a buffer of class, and reports whether it did: a full
// pool keeps nothing more and the caller frees b.
func (p *bufferPool[T]) put(class int, b T) bool {
	if p.bytes+class > poolMax {
		return false
	}
	if p.free == nil {
		p.free = map[int][]T{}
	}
	p.free[class] = append(p.free[class], b)
	p.bytes += class
	return true
}

// drain hands every kept buffer to release and empties the pool.
func (p *bufferPool[T]) drain(release func(T)) {
	for _, l := range p.free {
		for _, b := range l {
			release(b)
		}
	}
	*p = bufferPool[T]{}
}
