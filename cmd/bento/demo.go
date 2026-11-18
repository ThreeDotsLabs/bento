package main

import (
	"bytes"
	"image"
	"image/png"

	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/appicon"
	"github.com/ThreeDotsLabs/bento/internal/demo/live"
	"github.com/ThreeDotsLabs/bento/internal/demo/storyboard"
	"github.com/ThreeDotsLabs/bento/internal/ui"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func demoPlayer() live.PlayOpener {
	return func(size image.Point, scale float32, user *ui.UI) (*storyboard.Player, error) {
		th, err := theme.New(theme.WithSystemFonts())
		if err != nil {
			return nil, err
		}
		o := storyboard.Options{Size: size, Scale: scale, Theme: th, Icon: appIconOp(), AppIcon: wholeIconOp()}
		return storyboard.NewPlayer(o, user, storyboard.Journey)
	}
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
