//go:build linux

package sound

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jfreymuth/pulse/proto"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const pulseLatency = 200 * time.Millisecond

type pulseOut struct {
	c            *proto.Client
	conn         io.Closer
	mu           sync.Mutex
	m            *mixer
	index        uint32
	made         bool
	owed         int
	buf          []float32
	raw          []byte
	shut, broken bool
	failed       error
	bps          int
	underflows   atomic.Int64
	leastAhead   int64
	done         chan struct{}
	doneOnce     sync.Once
}

func pulseServer(fsys files.FS) (string, error) {
	if s := fsys.Getenv("PULSE_SERVER"); s != "" {
		return s, nil
	}
	dir := fsys.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		return "", errors.New("no sound server: XDG_RUNTIME_DIR is not set")
	}
	return "unix:" + filepath.Join(dir, "pulse", "native"), nil
}

func dialPulse(server string) (*pulseOut, error) {
	c, conn, err := proto.Connect(server)
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, fmt.Errorf("the sound server at %s does not answer", server)
	}
	if err != nil {
		return nil, fmt.Errorf("no sound server at %s: %w", server, err)
	}
	o := &pulseOut{c: c, conn: conn, leastAhead: -1, done: make(chan struct{})}
	c.Callback = o.heard
	props := proto.PropList{
		"application.name":      proto.PropListString("bento"),
		"application.icon_name": proto.PropListString("bento"),
	}
	if err := c.Request(&proto.SetClientName{Props: props}, &proto.SetClientNameReply{}); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("the sound server at %s: %w", server, err)
	}
	return o, nil
}

func (o *pulseOut) use(m *mixer) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.m = m
	o.bps = int(m.rate) * 8
	m.onDone = func() { o.doneOnce.Do(func() { close(o.done) }) }
}

func (o *pulseOut) start() error {
	rate := uint32(o.bps / 8)
	req := proto.CreatePlaybackStream{
		SampleSpec:            proto.SampleSpec{Format: proto.FormatFloat32LE, Channels: 2, Rate: rate},
		ChannelMap:            proto.ChannelMap{proto.ChannelLeft, proto.ChannelRight},
		SinkIndex:             proto.Undefined,
		BufferMaxLength:       proto.Undefined,
		BufferTargetLength:    uint32(pulseLatency.Seconds()*float64(rate)) * 8,
		BufferPrebufferLength: proto.Undefined,
		BufferMinimumRequest:  proto.Undefined,
		ChannelVolumes:        proto.ChannelVolumes{0x10000, 0x10000},
		AdjustLatency:         true,
		Properties:            proto.PropList{"media.name": proto.PropListString("bento's demo")},
	}
	var reply proto.CreatePlaybackStreamReply
	if err := o.c.Request(&req, &reply); err != nil {
		return fmt.Errorf("the sound server would not play: %w", err)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.index, o.made = reply.StreamIndex, true
	o.write(int(reply.Missing) + o.owed)
	o.owed = 0
	return nil
}

func (o *pulseOut) heard(msg any) {
	switch msg := msg.(type) {
	case *proto.Request:
		o.mu.Lock()
		defer o.mu.Unlock()
		if !o.made {
			o.owed += int(msg.Length)
			return
		}
		o.write(int(msg.Length))
	case *proto.Underflow:
		o.underflows.Add(1)
	case *proto.PlaybackStreamKilled, *proto.ConnectionClosed:
		o.mu.Lock()
		defer o.mu.Unlock()
		if o.failed == nil {
			o.failed = errors.New("the sound server ended the stream")
		}
	}
}

func (o *pulseOut) write(n int) {
	frames := n / 8
	if o.shut || o.failed != nil || frames <= 0 {
		return
	}
	if cap(o.buf) < 2*frames {
		o.buf, o.raw = make([]float32, 2*frames), make([]byte, 8*frames)
	}
	buf, raw := o.buf[:2*frames], o.raw[:8*frames]
	if o.broken {
		clear(buf)
	} else if _, ok := crash.Catch("playing the demo's sound", func() { o.m.render(buf) }); !ok {
		o.broken = true
		clear(buf)
	}
	for i, v := range buf {
		binary.LittleEndian.PutUint32(raw[4*i:], math.Float32bits(v))
	}
	if err := o.c.Send(o.index, raw); err != nil {
		o.failed = err
	}
}

func (o *pulseOut) with(call func(*mixer)) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.shut && !o.broken {
		call(o.m)
	}
}

func (o *pulseOut) latency() (time.Duration, error) {
	o.mu.Lock()
	index, failed := o.index, o.failed
	o.mu.Unlock()
	if failed != nil {
		return 0, failed
	}
	now := time.Now()
	var r proto.GetPlaybackLatencyReply
	err := o.c.Request(&proto.GetPlaybackLatency{StreamIndex: index, Time: proto.Time{Seconds: uint32(now.Unix()), Microseconds: uint32(now.Nanosecond() / 1000)}}, &r)
	if err != nil {
		return 0, err
	}
	ahead := max(0, r.WriteIndex-r.ReadIndex)
	o.mu.Lock()
	if o.leastAhead < 0 || ahead < o.leastAhead {
		o.leastAhead = ahead
	}
	o.mu.Unlock()
	return time.Duration(r.Latency)*time.Microsecond + time.Duration(ahead)*time.Second/time.Duration(o.bps), nil
}

func (o *pulseOut) ahead() (float64, int64, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.leastAhead < 0 {
		return 0, 0, false
	}
	return float64(o.leastAhead) / float64(o.bps), o.underflows.Load(), true
}

func (o *pulseOut) isDone() bool {
	select {
	case <-o.done:
		return true
	default:
		return false
	}
}

func (o *pulseOut) close() {
	o.mu.Lock()
	o.shut = true
	made, index := o.made, o.index
	o.mu.Unlock()
	if made {
		_ = o.c.Request(&proto.DeletePlaybackStream{StreamIndex: index}, nil)
	}
	_ = o.conn.Close()
}
