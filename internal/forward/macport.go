package forward

import (
	"strconv"
	"strings"
)

const (
	MaxPort       = 65535
	FirstOpenPort = 1024
)

func CheckMacPort(text string) (port int, why Why, offer int, ok bool) {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || n < 1 || n > MaxPort {
		return 0, BadPort, 0, false
	}
	if why, offer = CheckMacPortNumber(n); why != 0 {
		return n, why, offer, false
	}
	return n, 0, 0, true
}

func CheckMacPortNumber(n int) (why Why, offer int) {
	switch {
	case n < 1 || n > MaxPort:
		return BadPort, 0
	case n == 443:
		return Privileged, 8443
	case n < FirstOpenPort:
		return Privileged, 8000 + n
	}
	return 0, 0
}

const nearestTries = 100

func NearestFree(port int, free func(int) bool) int {
	for p, tries := max(port+1, FirstOpenPort), 0; p <= MaxPort && tries < nearestTries; p, tries = p+1, tries+1 {
		if free(p) {
			return p
		}
	}
	return 0
}

type Suggestion struct {
	MacPort int
	Taken   int
	Last    bool
}

func Suggest(port, last int, free func(int) bool) Suggestion {
	if last > 0 && free(last) {
		return Suggestion{MacPort: last, Last: true}
	}
	same := port
	if why, offer := CheckMacPortNumber(port); why == Privileged {
		same = offer
	}
	if same != last && free(same) {
		return Suggestion{MacPort: same}
	}
	taken := same
	if last > 0 {
		taken = last
	}
	return Suggestion{MacPort: NearestFree(same, free), Taken: taken}
}
