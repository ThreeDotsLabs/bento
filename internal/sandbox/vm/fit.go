package vm

import "fmt"

const MaxMountsLima = 19

type TooManyFolders struct {
	Need, Max int
}

func (e *TooManyFolders) Error() string { return e.Said() }

func (e *TooManyFolders) Said() string {
	return fmt.Sprintf("lima gives a VM at most %d of this Mac's folders, and it would need %d.", e.Max, e.Need)
}

const SpareRoom = 4

func Fit(had, need, spare []Mount, max, spareMax int) []Mount {
	var chosen []Mount
	room := func(ms []Mount, max int) bool {
		return max <= 0 || len(Cover(chosen, ms)) <= max
	}
	chosen = Cover(nil, need)
	for _, m := range had {
		if room([]Mount{m}, max) {
			chosen = Cover(chosen, []Mount{m})
		}
	}
	for _, m := range spare {
		if room([]Mount{m}, spareMax) {
			chosen = Cover(chosen, []Mount{m})
		}
	}
	var out []Mount
	for _, m := range had {
		for _, c := range chosen {
			if c == m {
				out = append(out, m)
				break
			}
		}
	}
	return Cover(out, chosen)
}
