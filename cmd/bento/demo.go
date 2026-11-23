package main

import (
	"bytes"
	"image"
	"image/png"
	"log"

	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/appicon"
	"github.com/ThreeDotsLabs/bento/internal/demo/live"
	"github.com/ThreeDotsLabs/bento/internal/demo/sound"
	"github.com/ThreeDotsLabs/bento/internal/demo/storyboard"
	"github.com/ThreeDotsLabs/bento/internal/ui"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func demoPlayer() live.PlayOpener {
	return func(size image.Point, scale float32, user *ui.UI, muted bool) (*storyboard.Player, error) {
		th, err := theme.New(theme.WithSystemFonts())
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
