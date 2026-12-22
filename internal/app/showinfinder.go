package app

import "github.com/ThreeDotsLabs/bento/internal/core"

func (a *App) showInFinder(ev core.ShowInFinderRequested) {
	if a.ShowInFinder == nil {
		return
	}
	if ev.Beside != "" && a.OpenTarget != nil {
		open, files := a.OpenTarget, a.Files
		a.background(func() {
			err := files.MkdirAll(ev.Beside, 0o755)
			if err == nil {
				err = open(ev.Beside)
			}
			if err != nil {
				a.post(func() {
					a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Can't open " + ev.Beside, Body: errWords(pathless(err))}})
				})
			}
		})
	}
	a.ShowInFinder(ev.Paths...)
}
