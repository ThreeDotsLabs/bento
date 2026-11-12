package main

import (
	"flag"
	"fmt"
	"image"
	"io"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type demoPlay struct {
	trace      string
	size       image.Point
	first      bool
	quitAfter  bool
	cpuProfile string
	every      time.Duration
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
	fs.BoolVar(&p.quitAfter, "quit-after", false, "close the window once the setup card is up")
	fs.StringVar(&p.cpuProfile, "cpuprofile", "", "write the run's CPU profile to this file")
	fs.DurationVar(&p.every, "pictures-every", pictureEvery, "how often a frame is drawn into a picture; 0 is every frame")
	if err := fs.Parse(args); err != nil {
		return nil, err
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
