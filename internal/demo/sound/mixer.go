package sound

import (
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

type mixLevel struct{ v, target, up, down float64 }

func (l *mixLevel) step(dt float64) {
	switch {
	case l.v < l.target:
		l.v = min(l.target, l.v+stepOf(dt, l.up))
	case l.v > l.target:
		l.v = max(l.target, l.v-stepOf(dt, l.down))
	}
}

func stepOf(dt, whole float64) float64 {
	if whole <= 0 {
		return 1
	}
	return dt / whole
}

var (
	dipStart   = mixLevel{1, 1, 0.3 / 0.2, 0.05 / 0.2}
	holdStart  = mixLevel{1, 1, 0.2 / 0.7, 0.2 / 0.7}
	muteStart  = mixLevel{1, 1, 0.15, 0.15}
	bedStart   = mixLevel{1, 1, 0, 0.3}
	otherStart = mixLevel{0, 0, 0, 0.3}
	voiceStart = mixLevel{1, 1, 0, 0.1}
)

const gateFadeFor = 0.015

type mixTrack struct {
	pcm                              *pcm
	loop, bar, beat, ending, endFade int64
	gain                             float64
}

func (t *mixTrack) loopLen() int64 {
	loop := t.loop
	if loop <= 0 || loop > t.pcm.frames() {
		loop = t.pcm.frames()
	}
	if t.beat > 0 && loop >= t.beat {
		loop = loop / t.beat * t.beat
	}
	return loop
}

type mixBed struct {
	live        bool
	name        string
	t           *mixTrack
	pos         int64
	startAt     int64
	loop        int64
	over, gated bool
	cutAt       int64
}

func (b *mixBed) start(name string, t *mixTrack, from, now int64) {
	*b = mixBed{live: true, name: name, t: t, startAt: now, loop: t.loopLen()}
	if from > 0 && b.loop > 0 {
		from %= b.loop
	} else {
		from = 0
	}
	if t.beat > 0 {
		from = from / t.beat * t.beat
	}
	b.pos = from
}

func (b *mixBed) ending(name string, t *mixTrack, at int64) {
	*b = mixBed{live: true, name: name, t: t, pos: t.ending, startAt: at, over: true}
}

func (b *mixBed) next(now int64) (float32, float32) {
	if !b.live || now < b.startAt {
		return 0, 0
	}
	if b.over {
		if b.pos >= b.t.pcm.frames() {
			return 0, 0
		}
		l, r := b.t.pcm.frame(b.pos)
		b.pos++
		return l, r
	}
	l, r := b.t.pcm.frame(b.pos)
	b.pos++
	if b.pos >= b.loop {
		b.pos = 0
	}
	return l, r
}

func (b *mixBed) gate(now, fade int64) float64 {
	if !b.gated || now <= b.cutAt-fade {
		return 1
	}
	if now >= b.cutAt {
		return 0
	}
	return float64(b.cutAt-now) / float64(fade)
}

type mixer struct {
	rate                                                    float64
	tracks                                                  map[string]*mixTrack
	clips                                                   map[string]*pcm
	now                                                     int64
	bed, other                                              *mixBed
	gateFrames                                              int64
	bedLevel, otherLevel, voiceLevel, dip, hold, mute, fade mixLevel
	ducked                                                  bool
	duck, duckFrom, duckTo, duckFor                         float64
	duckStart                                               int64
	dipTo                                                   float64
	dipUntil                                                int64
	voice                                                   *pcm
	voicePos                                                int64
	paused                                                  bool
	speaking, held                                          bool
	fx                                                      *pcm
	fxPos                                                   int64
	fading, done                                            bool
	onDone                                                  func()
}

func newMixer(rate float64, tracks map[string]*mixTrack, clips map[string]*pcm) *mixer {
	m := &mixer{rate: rate, tracks: tracks, clips: clips, bed: &mixBed{}, other: &mixBed{}}
	m.gateFrames = max(1, int64(gateFadeFor*rate+0.5))
	m.bedLevel, m.otherLevel, m.voiceLevel = bedStart, otherStart, voiceStart
	m.dip, m.hold, m.mute = dipStart, holdStart, muteStart
	m.fade = mixLevel{1, 1, 0, FadeFor.Seconds()}
	m.duck, m.duckFrom, m.duckTo = 1, 1, 1
	return m
}

func (m *mixer) frames(seconds float64) int64 { return int64(seconds*m.rate + 0.5) }

func (m *mixer) bedFrom(name string, from int64) {
	t := m.tracks[name]
	if m.done || t == nil {
		return
	}
	if m.bed.live {
		m.bed, m.other = m.other, m.bed
		m.otherLevel = m.bedLevel
		m.otherLevel.target = 0
	}
	m.bedLevel.v, m.bedLevel.target = 1, 1
	m.bed.start(name, t, from, m.now)
}

func (m *mixer) endBed(margin int64) {
	b := m.bed
	if m.done || !b.live || b.over || b.gated {
		return
	}
	t := b.t
	if t.bar > 0 {
		at := m.now + toDownbeat(b.pos, b.loop, t.bar, margin)
		if m.other.live {
			*m.other = mixBed{}
		}
		m.bed, m.other = m.other, m.bed
		m.otherLevel = m.bedLevel
		m.other.gated, m.other.cutAt = true, at
		m.bed.ending(m.other.name, t, at)
		m.bedLevel = bedStart
		return
	}
	endFade := float64(t.endFade) / m.rate
	m.bed, m.other = m.other, m.bed
	m.otherLevel = m.bedLevel
	m.otherLevel.down = endFade
	m.otherLevel.target = 0
	m.bed.ending(m.other.name, t, m.now)
	m.bedLevel = mixLevel{0, 1, endFade, 0.3}
}

func toDownbeat(pos, loop, bar, margin int64) int64 {
	if p := pos + margin; p < loop {
		return min(ceilTo(p, bar), loop) - pos
	}
	return loop - pos + ceilTo((pos+margin-loop)%loop, bar)
}

func ceilTo(v, step int64) int64 {
	if r := v % step; r != 0 {
		return v + step - r
	}
	return v
}

func (m *mixer) play(name string, dip float64, dipFor int64) {
	c := m.clips[name]
	if m.done || c == nil {
		return
	}
	m.fx, m.fxPos = c, 0
	if dip > 0 {
		m.dipTo, m.dipUntil = dip, m.now+dipFor
	}
}

func (m *mixer) say(line string) {
	c := m.clips[line]
	if m.done || c == nil {
		return
	}
	m.voice, m.voicePos = c, 0
	m.voiceLevel = voiceStart
	m.speaking = true
	m.paused = m.held
}

func (m *mixer) hush() {
	m.speaking = false
	m.voiceLevel.target = 0
}

func (m *mixer) setHold(on bool) {
	if m.done || m.held == on {
		return
	}
	m.held = on
	if on {
		m.paused = true
	} else if m.speaking {
		m.paused = false
	}
}

func (m *mixer) setMute(on bool) { m.mute.target = levelOf(!on, 0) }
func (m *mixer) setDuck(on bool) { m.ducked = on }

func (m *mixer) startFade() {
	if m.done || m.fading {
		return
	}
	m.fading = true
	m.fade.target = 0
}

func (m *mixer) stop() { m.finish() }

func (m *mixer) finish() {
	if m.done {
		return
	}
	m.done = true
	m.voice, m.fx = nil, nil
	*m.bed, *m.other = mixBed{}, mixBed{}
	if m.onDone != nil {
		m.onDone()
	}
}

func levelOf(up bool, down float64) float64 {
	if up {
		return 1
	}
	return down
}

func (m *mixer) tick() {
	dt := 1 / m.rate
	m.duckStep()
	m.dip.target = 1
	if m.now < m.dipUntil {
		m.dip.target = m.dipTo
	}
	m.hold.target = levelOf(!m.held, HoldLevel)
	for _, l := range [...]*mixLevel{&m.dip, &m.hold, &m.mute, &m.fade, &m.bedLevel, &m.otherLevel, &m.voiceLevel} {
		l.step(dt)
	}
	if o := m.other; o.live && (m.otherLevel.v <= 0 || o.gated && m.now >= o.cutAt) {
		*o = mixBed{}
	}
	if m.voiceLevel.target <= 0 && m.voiceLevel.v <= 0 {
		m.voice = nil
		m.voiceLevel.target, m.voiceLevel.v = 1, 1
	}
	if m.fading && m.fade.v <= 0 {
		m.finish()
	}
}

func (m *mixer) duckStep() {
	to := levelOf(!m.ducked, DuckLevel)
	if to != m.duckTo {
		m.duckFrom, m.duckTo, m.duckStart = m.duck, to, m.now
		part := abs(to-m.duckFrom) / (1 - DuckLevel)
		whole := DuckBack
		if to < m.duckFrom {
			whole = DuckDown
		}
		m.duckFor = whole.Seconds() * part
	}
	if m.duck == m.duckTo {
		return
	}
	u := 1.0
	if m.duckFor > 0 {
		u = min(1, float64(m.now-m.duckStart)/m.rate/m.duckFor)
	}
	m.duck = m.duckFrom + (m.duckTo-m.duckFrom)*u*u*(3-2*u)
}

func abs(v float64) float64 { return max(v, -v) }

func (m *mixer) render(out []float32) {
	for i := 0; i+1 < len(out); i += 2 {
		if m.done {
			clear(out[i:])
			return
		}
		m.tick()
		if m.done {
			clear(out[i:])
			return
		}
		bl, br := m.bed.next(m.now)
		ol, or := m.other.next(m.now)
		beds := m.duck * m.dip.v * m.hold.v
		gb := m.bedLevel.v * m.bed.gate(m.now, m.gateFrames) * gainOf(m.bed) * beds
		og := m.otherLevel.v * m.other.gate(m.now, m.gateFrames) * gainOf(m.other) * beds
		l := float64(bl)*gb + float64(ol)*og
		r := float64(br)*gb + float64(or)*og
		if m.voice != nil && !m.paused {
			if m.voicePos < m.voice.frames() {
				vl, vr := m.voice.frame(m.voicePos)
				m.voicePos++
				l += float64(vl) * m.voiceLevel.v
				r += float64(vr) * m.voiceLevel.v
			} else {
				m.voice, m.speaking = nil, false
			}
		}
		if m.fx != nil {
			if m.fxPos < m.fx.frames() {
				fl, fr := m.fx.frame(m.fxPos)
				m.fxPos++
				l += float64(fl)
				r += float64(fr)
			} else {
				m.fx = nil
			}
		}
		main := m.mute.v * m.fade.v
		out[i], out[i+1] = float32(l*main), float32(r*main)
		m.now++
	}
}

func gainOf(b *mixBed) float64 {
	if b.t == nil {
		return 0
	}
	return b.t.gain
}

func loadMixer() (*mixer, error) {
	if err := LinesError(); err != nil {
		return nil, err
	}
	type job struct {
		name, file string
		gain       float32
		track      *Track
	}
	var jobs []job
	for _, t := range Tracks {
		jobs = append(jobs, job{name: t.Name, file: t.File, gain: 1, track: &t})
	}
	for _, e := range Effects {
		jobs = append(jobs, job{name: e.Name, file: e.File, gain: float32(e.Gain)})
	}
	for _, l := range Lines() {
		jobs = append(jobs, job{name: l.Name, file: l.File, gain: 1})
	}
	type done struct {
		p    *pcm
		rate int
		err  error
	}
	out := make([]done, len(jobs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, max(1, min(4, runtime.NumCPU()/2)))
	for i, j := range jobs {
		wg.Add(1)
		crash.Go("decoding the demo's sound", func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			b, err := Asset(j.file)
			if err != nil {
				out[i].err = err
				return
			}
			p, rate, err := decodeMP3(b, j.gain)
			if err != nil {
				err = fmt.Errorf("%s: %w", j.file, err)
			}
			out[i] = done{p, rate, err}
		})
	}
	wg.Wait()
	rate := 0
	tracks, clips := map[string]*mixTrack{}, map[string]*pcm{}
	for i, j := range jobs {
		d := out[i]
		if d.err != nil {
			return nil, d.err
		}
		if d.p == nil {
			return nil, fmt.Errorf("%s could not be decoded", j.file)
		}
		if rate == 0 {
			rate = d.rate
		} else if d.rate != rate {
			return nil, fmt.Errorf("%s is at %d Hz, the others at %d", j.file, d.rate, rate)
		}
		if j.track == nil {
			clips[j.name] = d.p
			continue
		}
		t := j.track
		at := func(d time.Duration) int64 { return int64(d.Seconds()*float64(rate) + 0.5) }
		tracks[j.name] = &mixTrack{pcm: d.p, loop: at(t.LoopEnd), bar: at(t.Bar), beat: at(t.Beat), ending: min(at(t.Ending), d.p.frames()), endFade: at(t.EndFade), gain: t.Gain()}
	}
	return newMixer(float64(rate), tracks, clips), nil
}
