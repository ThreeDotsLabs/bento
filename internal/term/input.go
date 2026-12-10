package term

import (
	"errors"
	"fmt"
	"io"
	"sync"
)

var errEnded = errors.New("the terminal's program has ended")

var errClosed = fmt.Errorf("the terminal is closed: %w", io.ErrClosedPipe)

type inputQueue struct {
	mu      sync.Mutex
	pending []byte
	writing bool
	now     *ptyNow
	direct  int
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
	if q.now != nil && len(q.pending) == 0 && !q.writing {
		n, err := q.now.write(p)
		if err != nil {
			q.err = fmt.Errorf("writing to the terminal: %w", err)
			return q.err
		}
		q.direct += n
		if p = p[n:]; len(p) == 0 {
			return nil
		}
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
		q.writing = len(buf) > 0
		q.mu.Unlock()
		if len(buf) == 0 {
			continue
		}
		_, err := s.pty.Write(buf)
		q.mu.Lock()
		q.writing = false
		if err != nil {
			q.err = fmt.Errorf("writing to the terminal: %w", err)
			q.mu.Unlock()
			return
		}
		q.mu.Unlock()
	}
}
