package main

import (
	"log"
	"sync/atomic"

	"github.com/ThreeDotsLabs/bento/internal/app"
	"github.com/ThreeDotsLabs/bento/internal/keytally"
	"github.com/ThreeDotsLabs/bento/internal/ui"
)

var keyTally atomic.Pointer[keytally.Behind]

func startKeyTally(statePath string, a *app.App, view *ui.UI) {
	b := keytally.NewBehind(keytally.NewFile(macFiles, keytally.PathBeside(statePath)))
	keyTally.Store(b)
	if err := view.SetKeyTally(b); err != nil {
		log.Printf("key tally: %v", err)
	}
	a.SetKeyUses(b.Latest)
	view.EnableKeysIntro()
}

func logKeyTally(view *ui.UI) {
	if err := view.KeyTallyErr(); err != nil {
		log.Printf("key tally: %v", err)
	}
}

func quitKeyTally() {
	if b := keyTally.Load(); b != nil {
		if err := b.Wait(); err != nil {
			log.Printf("key tally: %v", err)
		}
	}
}
