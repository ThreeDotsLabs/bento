package main

import (
	"bytes"
	"image"
	"image/png"
	"log"
	"sync"

	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/appicon"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/demo/live"
	"github.com/ThreeDotsLabs/bento/internal/demo/sound"
	"github.com/ThreeDotsLabs/bento/internal/demo/storyboard"
	"github.com/ThreeDotsLabs/bento/internal/ui"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type demoFonts struct {
	once sync.Once
	done chan struct{}
	th   *theme.Theme
	err  error
}

func newDemoFonts() *demoFonts { return &demoFonts{done: make(chan struct{})} }

func (f *demoFonts) start() {
	f.once.Do(func() {
		crash.Go("loading the demo's fonts", func() {
			defer close(f.done)
			f.th, f.err = theme.New(theme.WithSystemFonts())
		})
	})
}

func (f *demoFonts) theme() (*theme.Theme, error) {
	f.start()
	select {
	case <-f.done:
		if f.err != nil {
			return nil, f.err
		}
		mt := *f.th.Theme
		return &theme.Theme{Theme: &mt, EmojiErr: f.th.EmojiErr}, nil
	default:
		return nil, live.ErrNotReady
	}
}

func demoPlayer(fonts *demoFonts) live.PlayOpener {
	return func(size image.Point, scale float32, user *ui.UI, muted bool) (*storyboard.Player, error) {
		th, err := fonts.theme()
		if err != nil {
			return nil, err
		}
		o := storyboard.Options{Size: size, Scale: scale, Theme: th, Icon: appIconOp(), AppIcon: wholeIconOp(), Muted: muted, OpenSound: demoSound}
		return storyboard.NewPlayer(o, user, storyboard.Journey)
	}
}

func demoSound() sound.Device {
	if play != nil && !play.sound {
		return &sound.Recorder{}
	}
	return sound.NewNative(macFiles, log.Printf)
}

func appIconOp() paint.ImageOp {
	img, err := png.Decode(bytes.NewReader(appicon.PlainPNG()))
	if err != nil {
		return paint.ImageOp{}
	}
	return paint.NewImageOp(img)
}

func wholeIconOp() paint.ImageOp {
	img, err := png.Decode(bytes.NewReader(appicon.PNG()))
	if err != nil {
		return paint.ImageOp{}
	}
	return paint.NewImageOp(img)
}
