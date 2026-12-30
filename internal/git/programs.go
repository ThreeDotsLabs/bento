package git

import (
	"sync"
	"time"
)

type Programs struct {
	mu     sync.Mutex
	byPath map[string]program
}

type program struct {
	size   int64
	at     time.Time
	binary bool
}
