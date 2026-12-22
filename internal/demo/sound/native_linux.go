//go:build linux

package sound

import (
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Native struct {
	calls   chan func(*mixer)
	once    sync.Once
	mu      sync.Mutex
	out     *pulseOut
	closed  bool
	ready   chan struct{}
	logf    func(format string, args ...any)
	latency atomic.Int64
	lost    bool
}

const latencyEvery = 500 * time.Millisecond

const nativeQueue = 256

const endWait = FadeFor + time.Second

func NewNative(fsys files.FS, logf func(format string, args ...any)) *Native {
	if logf == nil {
		logf = log.Printf
	}
	n := &Native{calls: make(chan func(*mixer), nativeQueue), ready: make(chan struct{}), logf: logf}
	crash.Go("the demo's sound", func() { n.run(fsys) })
	return n
}

func (n *Native) run(fsys files.FS) {
	out, err := openPulse(fsys)
	if err == nil && !n.drain(out) {
		out.close()
		close(n.ready)
		return
	}
	if err == nil {
		if err = out.start(); err != nil {
			out.close()
			out = nil
		}
	}
	n.mu.Lock()
	n.out = out
	n.mu.Unlock()
	close(n.ready)
	if err != nil {
		n.logf("demo sound: off, it couldn't start: %v", err)
	}
	n.readLatency(out)
	tick := time.NewTicker(latencyEvery)
	defer tick.Stop()
	for {
		select {
		case call, ok := <-n.calls:
			if !ok {
				n.end(out)
				return
			}
			if out != nil {
				out.with(call)
			}
		case <-tick.C:
			n.readLatency(out)
		}
	}
}

func openPulse(fsys files.FS) (*pulseOut, error) {
	server, err := pulseServer(fsys)
	if err != nil {
		return nil, err
	}
	out, err := dialPulse(server)
	if err != nil {
		return nil, err
	}
	m, err := loadMixer()
	if err != nil {
		out.close()
		return nil, err
	}
	out.use(m)
	return out, nil
}

func (n *Native) drain(out *pulseOut) bool {
	for {
		select {
		case call, ok := <-n.calls:
			if !ok {
				return false
			}
			out.with(call)
		default:
			return true
		}
	}
}

func (n *Native) readLatency(out *pulseOut) {
	if out == nil || n.lost {
		return
	}
	l, err := out.latency()
	if err != nil {
		n.lost = true
		n.logf("demo sound: off, the sound server went away: %v", err)
		return
	}
	n.latency.Store(int64(l))
}

func (n *Native) OutputLatency() time.Duration { return time.Duration(n.latency.Load()) }

func (n *Native) end(out *pulseOut) {
	if out == nil {
		return
	}
	n.sayQueue(out)
	if !out.isDone() {
		select {
		case <-out.done:
			time.Sleep(n.OutputLatency())
		case <-time.After(endWait):
		}
	}
	out.close()
}

func (n *Native) sayQueue(out *pulseOut) {
	ahead, dry, ok := out.ahead()
	if !ok {
		return
	}
	n.logf("demo sound: the music was at least %.2f s scheduled ahead of what played; it ran dry %d times", ahead, dry)
}

func (n *Native) do(call func(*mixer)) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.hand(call)
}

func (n *Native) hand(call func(*mixer)) {
	if n.closed {
		return
	}
	select {
	case n.calls <- call:
	default:
		n.once.Do(func() { n.logf("demo sound: more calls than it could take; one went unplayed") })
	}
}

func (n *Native) last(call func(*mixer)) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if !n.closed {
		n.hand(call)
		n.closed = true
		close(n.calls)
	}
}

func (n *Native) Bed(track string) { n.do(func(m *mixer) { m.bedFrom(track, 0) }) }

func (n *Native) BedFrom(track string, from time.Duration) {
	n.do(func(m *mixer) { m.bedFrom(track, m.frames(from.Seconds())) })
}

func (n *Native) EndBed() { n.do(func(m *mixer) { m.endBed(m.frames(EndMargin.Seconds())) }) }

func (n *Native) Play(effect string) {
	e, ok := EffectOf(effect)
	if !ok {
		return
	}
	n.do(func(m *mixer) { m.play(effect, e.Dip, m.frames(e.DipFor.Seconds())) })
}

func (n *Native) Say(line string, _ ...OnWord) { n.do(func(m *mixer) { m.say(line) }) }
func (n *Native) Hold(on bool)                 { n.do(func(m *mixer) { m.setHold(on) }) }
func (n *Native) Mute(on bool)                 { n.do(func(m *mixer) { m.setMute(on) }) }
func (n *Native) Hush()                        { n.do(func(m *mixer) { m.hush() }) }
func (n *Native) Duck(on bool)                 { n.do(func(m *mixer) { m.setDuck(on) }) }
func (n *Native) Fade()                        { n.last(func(m *mixer) { m.startFade() }) }
func (n *Native) Stop()                        { n.last(func(m *mixer) { m.stop() }) }

type nativeState struct {
	bed              string
	ending, speaking bool
	beds, main       float64
	latency          time.Duration
	now              int64
	underflows       int64
}

func (n *Native) state(within time.Duration) (nativeState, bool) {
	select {
	case <-n.ready:
	case <-time.After(within):
		return nativeState{}, false
	}
	n.mu.Lock()
	out := n.out
	n.mu.Unlock()
	if out == nil {
		return nativeState{}, false
	}
	var st nativeState
	out.mu.Lock()
	m := out.m
	if m.bed.live {
		st.bed = m.bed.name
	}
	st.ending, st.speaking = m.bed.over, m.speaking
	st.beds = m.duck * m.dip.v * m.hold.v
	st.main = m.mute.v * m.fade.v
	st.now = m.now
	out.mu.Unlock()
	st.latency, st.underflows = n.OutputLatency(), out.underflows.Load()
	return st, true
}
