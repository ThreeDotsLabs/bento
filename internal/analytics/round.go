package analytics

import "math/bits"

func RoundedDown(n uint64) uint32 {
	if n == 0 {
		return 0
	}
	return 1 << min(bits.Len64(n)-1, 31)
}

func nextPowerOfTwo(v uint64) uint64 {
	if v == 0 {
		return 1
	}
	return v * 2
}
