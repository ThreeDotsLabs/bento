package main

import (
	"flag"
	"fmt"
	"image"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/demo/live"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type demoPlay struct {
	trace      string
	size       image.Point
	first      bool
	quitAfter  bool
	nextAfter  time.Duration
	waitedAt   time.Time
	finish     bool
	backFrom   map[int]bool
	played     bool
	cpuProfile string
	every      time.Duration
	picturesOf map[string]bool
	sound      bool
}

const firstFor = 2 * time.Second

const quitHold = 2 * time.Second

var play *demoPlay

func parseDemoPlay(args []string, errOut io.Writer) (*demoPlay, error) {
	fs := flag.NewFlagSet("demo-play", flag.ContinueOnError)
	fs.SetOutput(errOut)
	p := &demoPlay{}
	size := fs.String("size", "", "the window's size in dp, WxH (1600x1000 when empty)")
	fs.StringVar(&p.trace, "trace", "", "write frames.log and pictures of the window into this folder")
	fs.BoolVar(&p.first, "first", false, "start at the first window, as a first launch does")
	fs.BoolVar(&p.quitAfter, "quit-after", false, "close the window once the last scene is at rest")
	fs.DurationVar(&p.nextAfter, "next-after", 2*time.Second, "press Next once a scene has waited this long; 0 waits for you")
	fs.BoolVar(&p.finish, "finish", false, "press Finish on the last scene too and trace the way out until your window is back")
	back := fs.String("back", "", "press Back once on the first rest of these scenes, as 3,1")
	fs.StringVar(&p.cpuProfile, "cpuprofile", "", "write the run's CPU profile to this file")
	fs.DurationVar(&p.every, "pictures-every", pictureEvery, "how often a frame is drawn into a picture; 0 is every frame")
	fs.BoolVar(&p.sound, "sound", false, "play the demo's sound out loud (without it, --trace writes what would play)")
	of := fs.String("pictures-of", "", "draw pictures of these keyframes only, as j-start,j-ship")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	for _, k := range strings.FieldsFunc(*of, func(r rune) bool { return r == ',' || r == ' ' }) {
		if p.picturesOf == nil {
			p.picturesOf = map[string]bool{}
		}
		p.picturesOf[k] = true
	}
	p.backFrom = map[int]bool{}
	for _, f := range strings.FieldsFunc(*back, func(r rune) bool { return r == ',' || r == ' ' }) {
		n, err := strconv.Atoi(f)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("--back %q: want scene numbers, as 3,1", *back)
		}
		p.backFrom[n] = true
	}
	if *size != "" {
		if _, err := fmt.Sscanf(*size, "%dx%d", &p.size.X, &p.size.Y); err != nil || p.size.X <= 0 || p.size.Y <= 0 {
			return nil, fmt.Errorf("--size %q: want WxH, as 1600x1000", *size)
		}
	}
	if p.trace != "" {
		abs, err := files.Abs(macFiles, p.trace)
		if err != nil {
			return nil, err
		}
		p.trace = abs
	}
	return p, nil
}

func demoPlayState() (string, error) {
	dir, err := macFiles.MkdirTemp("", "bento-demo-play-")
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "bento", "state.json"), nil
}

func (p *demoPlay) press(win *live.Window, now time.Time, tr live.Trace) {
	p.played = p.played || tr.Playing
	if !tr.Waiting || tr.Done && !p.finish {
		p.waitedAt = time.Time{}
		return
	}
	if p.waitedAt.IsZero() {
		p.waitedAt = now
		return
	}
	if now.Sub(p.waitedAt) < p.nextAfter {
		return
	}
	p.waitedAt = time.Time{}
	if p.backFrom[tr.SceneN] {
		delete(p.backFrom, tr.SceneN)
		win.Back()
		return
	}
	win.Next()
}

func (p *demoPlay) over(tr live.Trace) bool {
	p.played = p.played || tr.Playing
	if p.finish {
		return p.played && !tr.Playing && !tr.First
	}
	return tr.Playing && tr.Done
}
