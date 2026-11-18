package uiview

import (
	"fmt"
	"math"
	"time"
)

func ForWords(d time.Duration) string {
	secs := int(math.Round(max(d, 0).Seconds()))
	switch {
	case secs < 60:
		return fmt.Sprintf("%d s", secs)
	case secs%60 == 0:
		return fmt.Sprintf("%d min", secs/60)
	}
	return fmt.Sprintf("%d min %d s", secs/60, secs%60)
}
