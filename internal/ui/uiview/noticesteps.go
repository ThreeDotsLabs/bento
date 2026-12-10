package uiview

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func StepTime(d time.Duration) string {
	switch {
	case d < 10*time.Second:
		return fmt.Sprintf("%.1f s", d.Seconds())
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	}
	return fmt.Sprintf("%d min %02d s", int(d.Minutes()), int(d.Seconds())%60)
}

func ProgressStepTime(s core.ProgressStep, now time.Time) string {
	t := StepTime(s.Took(now))
	if s.State == core.StepNow && (s.Typical > 0 || s.Count.Rate > 0) {
		w := s.Count
		w.Since, w.Typical, w.Forecast = s.Start, s.Typical, s.Forecast
		if w := core.WaitWhen(w, now); w != "" {
			t += " · " + w
		}
	}
	return t
}
