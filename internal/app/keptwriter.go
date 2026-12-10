package app

import (
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type keptWriter struct {
	mu sync.Mutex
	b  []byte
}

func (k *keptWriter) Write(p []byte) (int, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.b = append(k.b, p...)
	if over := len(k.b) - remenv.MaxOutput; over > 0 {
		k.b = append(k.b[:0], k.b[over:]...)
	}
	return len(p), nil
}

func (k *keptWriter) String() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return string(k.b)
}
