package term

import (
	"errors"
	"fmt"
	"sync"
)

var errEnded = errors.New("the terminal's program has ended")

type inputQueue struct {
	mu      sync.Mutex
	pending []byte
	err     error
	wake    chan struct{}
}

func (s *Session) send(p []byte) error {
	select {
	case <-s.done:
		return errEnded
	default:
	}
	if s.pipe != nil {
		return s.pipe.input(p)
	}
	q := &s.in
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.err != nil {
		return q.err
	}
	q.pending = append(q.pending, p...)
	select {
	case q.wake <- struct{}{}:
	default:
	}
	return nil
}

func (s *Session) writeLoop() {
	q := &s.in
	var buf []byte
	for {
		select {
		case <-q.wake:
		case <-s.done:
			return
		}
		q.mu.Lock()
		buf, q.pending = q.pending, buf[:0]
		q.mu.Unlock()
		if _, err := s.pty.Write(buf); err != nil {
			q.mu.Lock()
			q.err = fmt.Errorf("writing to the terminal: %w", err)
			q.mu.Unlock()
			return
		}
	}
}
