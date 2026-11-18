package videoplay

import (
	"image"
	"sync"
	"time"
)

const MaxSide = 960

type Player struct {
	mu     sync.Mutex
	h      handle
	length time.Duration
	img    *image.RGBA
	seq    uint64
}

func Open(path string) (*Player, error) {
	h, length, err := open(path)
	if err != nil {
		return nil, err
	}
	return &Player{h: h, length: length}, nil
}

func (p *Player) Play() { p.do(handle.play) }

func (p *Player) Pause() { p.do(handle.pause) }

func (p *Player) Playing() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.h != 0 && p.h.playing()
}

func (p *Player) Seek(at time.Duration) {
	at = max(0, min(at, p.length))
	p.do(func(h handle) { h.seek(at) })
}

func (p *Player) Position() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.h == 0 {
		return 0
	}
	return p.h.position()
}

func (p *Player) Length() time.Duration { return p.length }

func (p *Player) Ended() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.h != 0 && p.h.ended()
}

func (p *Player) SetMuted(muted bool) { p.do(func(h handle) { h.setMuted(muted) }) }

func (p *Player) Muted() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.h != 0 && p.h.muted()
}

func (p *Player) Frame() (img *image.RGBA, seq uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.h == 0 {
		return p.img, p.seq
	}
	if next := p.h.next(); next != nil {
		p.img = next
		p.seq++
	}
	return p.img, p.seq
}

func (p *Player) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.h != 0 {
		p.h.close()
		p.h = 0
	}
}

func (p *Player) do(f func(handle)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.h != 0 {
		f(p.h)
	}
}
