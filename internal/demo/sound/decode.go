package sound

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	mp3 "github.com/hajimehoshi/go-mp3"
)

type pcm struct {
	ch   int
	data []float32
}

func (p *pcm) frames() int64 { return int64(len(p.data) / p.ch) }

func (p *pcm) frame(i int64) (float32, float32) {
	if p.ch == 1 {
		v := p.data[i]
		return v, v
	}
	return p.data[2*i], p.data[2*i+1]
}

type mp3Frame struct {
	header         [4]byte
	mono, info     bool
	delay, padding int64
	size           int
}

const decoderDelay = 529

const samplesPerFrame = 1152

func decodeMP3(b []byte, gain float32) (*pcm, int, error) {
	f, err := readMP3Frame(b)
	if err != nil {
		return nil, 0, err
	}
	d, err := mp3.NewDecoder(io.MultiReader(bytes.NewReader(b), bytes.NewReader(f.silent())))
	if err != nil {
		return nil, 0, err
	}
	raw, err := io.ReadAll(d)
	if err != nil {
		return nil, 0, err
	}
	total := int64(len(raw) / 4)
	per := int64(samplesPerFrame)
	if f.lowRate() {
		per /= 2
	}
	audio := total/per - 1
	start := decoderDelay + f.delay
	if f.info {
		audio--
		start += per
	}
	n := audio*per - f.delay - f.padding
	if audio <= 0 || n <= 0 || start+n > total {
		return nil, 0, fmt.Errorf("an mp3 of %d samples has none to play", total)
	}
	p := &pcm{ch: 2}
	if f.mono {
		p.ch = 1
	}
	p.data = make([]float32, n*int64(p.ch))
	g := gain / 32768
	for i := range n {
		at := (start + i) * 4
		l := float32(int16(binary.LittleEndian.Uint16(raw[at:])))
		if p.ch == 1 {
			p.data[i] = l * g
			continue
		}
		r := float32(int16(binary.LittleEndian.Uint16(raw[at+2:])))
		p.data[2*i], p.data[2*i+1] = l*g, r*g
	}
	return p, d.SampleRate(), nil
}

func readMP3Frame(b []byte) (mp3Frame, error) {
	var f mp3Frame
	i := 0
	if len(b) >= 10 && string(b[:3]) == "ID3" {
		i = 10 + (int(b[6]&0x7f)<<21 | int(b[7]&0x7f)<<14 | int(b[8]&0x7f)<<7 | int(b[9]&0x7f))
		if b[5]&0x10 != 0 {
			i += 10
		}
	}
	for ; i+4 <= len(b); i++ {
		if b[i] == 0xff && b[i+1]&0xe0 == 0xe0 && (b[i+1]>>1)&3 == 1 {
			break
		}
	}
	if i+4 > len(b) {
		return f, errors.New("no mp3 frame in the file")
	}
	copy(f.header[:], b[i:i+4])
	f.mono = (f.header[3]>>6)&3 == 3
	size, ok := f.frameSize()
	if !ok {
		return f, errors.New("an mp3 frame of no known rate")
	}
	f.size = size
	side := 32
	switch {
	case f.lowRate() && f.mono:
		side = 9
	case f.lowRate() || f.mono:
		side = 17
	}
	x := i + 4 + side
	if f.header[1]&1 == 0 {
		x += 2
	}
	if x+8 > len(b) || string(b[x:x+4]) != "Xing" && string(b[x:x+4]) != "Info" {
		return f, nil
	}
	f.info = true
	flags := binary.BigEndian.Uint32(b[x+4:])
	tag := x + 8
	for bit, n := range []int{4, 4, 100, 4} {
		if flags&(1<<bit) != 0 {
			tag += n
		}
	}
	if tag+24 > len(b) || b[tag] < 'A' || b[tag] > 'Z' {
		return f, nil
	}
	dp := b[tag+21 : tag+24]
	f.delay = int64(dp[0])<<4 | int64(dp[1])>>4
	f.padding = int64(dp[1]&0x0f)<<8 | int64(dp[2])
	return f, nil
}

func (f mp3Frame) lowRate() bool { return (f.header[1]>>3)&3 != 3 }

func (f mp3Frame) frameSize() (int, bool) {
	kbps := [2][15]int{
		{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},
	}
	rates := map[byte][3]int{3: {44100, 48000, 32000}, 2: {22050, 24000, 16000}, 0: {11025, 12000, 8000}}
	ri, bi := (f.header[2]>>2)&3, f.header[2]>>4
	rs, ok := rates[(f.header[1]>>3)&3]
	if !ok || ri == 3 || bi == 0 || bi == 15 {
		return 0, false
	}
	if f.lowRate() {
		return 72000 * kbps[1][bi] / rs[ri], true
	}
	return 144000 * kbps[0][bi] / rs[ri], true
}

func (f mp3Frame) silent() []byte {
	s := make([]byte, f.size)
	copy(s, f.header[:])
	s[1] |= 1
	s[2] &^= 0x02
	return s
}
