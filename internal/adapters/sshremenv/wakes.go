package sshremenv

import (
	"context"
	"hash/fnv"
	"net"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const wakeLookEvery = 2 * time.Second

func Wakes(ctx context.Context) <-chan struct{} {
	out := make(chan struct{}, 1)
	crash.Go("wakes", func() {
		last, lastNet := time.Now(), netPrint()
		tick := time.NewTicker(wakeLookEvery)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			now, nets := time.Now(), netPrint()
			woke := now.Round(0).Sub(last.Round(0))-now.Sub(last) > 5*time.Second
			if woke || nets != lastNet {
				select {
				case out <- struct{}{}:
				default:
				}
			}
			last, lastNet = now, nets
		}
	})
	return out
}

func netPrint() uint64 {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return 0
	}
	h := fnv.New64a()
	for _, ad := range addrs {
		_, _ = h.Write([]byte(ad.String()))
	}
	return h.Sum64()
}
