package usage

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func LiveLimit(l core.UsageLimit, now time.Time) core.UsageLimit {
	if !l.ResetsAt.IsZero() && !now.Before(l.ResetsAt) {
		l.Percent = 0
	}
	return l
}

func ResetShort(at, now time.Time) string {
	at = at.In(now.Location())
	if at.Sub(now) < 24*time.Hour {
		return at.Format("15:04")
	}
	return at.Format("Monday")
}

func AgentsWord(n int) string {
	if n == 1 {
		return "1 agent"
	}
	return fmt.Sprintf("%d agents", n)
}
