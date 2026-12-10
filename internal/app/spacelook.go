package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

func (a *App) loadSpaceLook(now time.Time, sp core.Space, f spacefile.File) {
	a.apply(now, core.SetSpaceLook{SpaceID: sp.ID, Key: core.LookIcon, Value: f.Icon, Mine: f.IconMine(), FromFile: true})
	a.apply(now, core.SetSpaceLook{SpaceID: sp.ID, Key: core.LookColour, Value: f.Colour, Mine: f.ColourMine(), FromFile: true})
}

func (a *App) saveSpaceLook(now time.Time, ev core.SpaceLookChanged) {
	sp, ok := a.State.Space(ev.SpaceID)
	if !ok || sp.Path == "" {
		return
	}
	root := expandPath(a.Files, sp.Path)
	layer := spacefile.Mine
	if ev.Project {
		layer = spacefile.Project
	}
	set := spacefile.SetIcon
	if ev.Key == core.LookColour {
		set = spacefile.SetColour
	}
	if err := set(a.Files, root, layer, ev.Value); err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't write " + layer.Rel(), Body: spaceWriteWords(a.State.PlaceNameOfPath(root), root, err) + ".\nThe space keeps the change until bento quits.", SpacePath: sp.Path}})
		return
	}
	if f, err := spacefile.Read(a.Files, root); err == nil {
		a.spaceFiles[sp.ID] = f.Hash
		a.loadSpaceLook(now, sp, f)
	}
}
