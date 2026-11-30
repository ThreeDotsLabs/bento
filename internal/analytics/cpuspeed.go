package analytics

import (
	"encoding/binary"
	"math"
	"time"
)

const (
	speedRuns   = 7
	speedPasses = 3
)

func CPUSpeed() uint32 {
	text := speedText()
	f := newRepeats(len(text))
	return cpuSpeedOf(bestOf(speedRuns, time.Now, func() {
		for range speedPasses {
			f.find(text)
		}
	}))
}

func bestOf(runs int, now func() time.Time, work func()) time.Duration {
	var best time.Duration
	for i := range runs {
		start := now()
		work()
		if took := now().Sub(start); i == 0 || took < best {
			best = took
		}
	}
	return best
}

type repeats struct {
	head []int32
	prev []int32
}

func newRepeats(size int) *repeats {
	return &repeats{head: make([]int32, 1<<15), prev: make([]int32, size)}
}

func (r *repeats) find(text []byte) uint64 {
	for i := range r.head {
		r.head[i] = -1
	}
	var sum uint64
	for i := 0; i+4 <= len(text); {
		h := (binary.LittleEndian.Uint32(text[i:]) * 2654435761) >> (32 - 15)
		bestLen, bestDist := 0, 0
		for j, tries := r.head[h], 0; j >= 0 && i-int(j) <= 32768 && tries < 32; j, tries = r.prev[j], tries+1 {
			n := 0
			for i+n < len(text) && n < 258 && text[int(j)+n] == text[i+n] {
				n++
			}
			if n > bestLen {
				bestLen, bestDist = n, i-int(j)
			}
		}
		r.prev[i], r.head[h] = r.head[h], int32(i)
		if bestLen >= 4 {
			sum = sum*31 + uint64(bestLen)<<16 + uint64(bestDist)
			i += bestLen
		} else {
			sum = sum*31 + uint64(text[i])
			i++
		}
	}
	return sum
}

func speedText() []byte {
	words := []string{"func", "return", "err", "nil", "if", "for", "range", "the", "agent", "worktree",
		"space", "bento", "import", "package", "string", "int", "{", "}", "(", ")", "\n\t"}
	const size = 1 << 20
	text := make([]byte, 0, size+16)
	x := uint64(0x9e3779b97f4a7c15)
	for len(text) < size {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		text = append(text, words[x%uint64(len(words))]...)
		text = append(text, ' ')
	}
	return text[:size]
}

func cpuSpeedOf(d time.Duration) uint32 {
	ms := float64(d) / float64(time.Millisecond)
	if ms <= 0 {
		return 0
	}
	k := math.Floor(2 * math.Log2(ms/25))
	for float64(speedStep(k+1)) <= ms {
		k++
	}
	for float64(speedStep(k)) > ms {
		k--
	}
	return speedStep(k)
}

func speedStep(k float64) uint32 {
	return uint32(math.Round(25 * math.Pow(2, k/2)))
}

func nextSpeedStep(v uint64) uint64 {
	if v == 0 {
		return 1
	}
	return uint64(speedStep(math.Round(2*math.Log2(float64(v)/25)) + 1))
}
