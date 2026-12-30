package computerawake

import (
	"context"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/computerawake"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const sleepsLookEvery = 2 * time.Second

const sleepsLeast = 5 * time.Second

func sleeps(ctx context.Context, reason func() core.ComputerSleepReason) <-chan computerawake.Slept {
	out := make(chan computerawake.Slept, 1)
	crash.Go("computerawake sleeps", func() {
		last := time.Now()
		tick := time.NewTicker(sleepsLookEvery)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			now := time.Now()
			if slept(now.Round(0).Sub(last.Round(0)), now.Sub(last)) {
				select {
				case out <- computerawake.Slept{From: last.Round(0), To: now.Round(0), Reason: reason()}:
				case <-ctx.Done():
					return
				}
			}
			last = now
		}
	})
	return out
}

func slept(wall, awake time.Duration) bool { return wall-awake > sleepsLeast }

func sleepReason(said string) core.ComputerSleepReason {
	switch said {
	case "Software Sleep", "Power Button Sleep":
		return core.ComputerSleepChosen
	case "Clamshell Sleep":
		return core.ComputerSleepLid
	case "Idle Sleep":
		return core.ComputerSleepIdle
	case "Thermal Emergency Sleep":
		return core.ComputerSleepHeat
	case "Low Power Sleep":
		return core.ComputerSleepLow
	}
	return core.ComputerSleepUnknown
}
