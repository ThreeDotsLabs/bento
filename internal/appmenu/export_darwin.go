//go:build darwin

package appmenu

import "C"

import "github.com/ThreeDotsLabs/bento/internal/crash"

//export bentoMenuRestart
func bentoMenuRestart() {
	defer crash.Recover("choosing Restart in the menu")
	chosen()
}

//export bentoMenuQuit
func bentoMenuQuit() {
	defer crash.Recover("choosing Quit in the menu")
	quitChosen()
}

//export bentoMenuRebuild
func bentoMenuRebuild(i C.int) {
	defer crash.Recover("choosing Build & restart in the menu")
	rebuildChosen(int(i))
}

//export bentoMenuAppearance
func bentoMenuAppearance(i C.int) {
	defer crash.Recover("choosing an appearance in the menu")
	appearanceChosen(int(i))
}

//export bentoMenuUndo
func bentoMenuUndo() {
	defer crash.Recover("choosing Undo in the menu")
	undoChosen()
}

//export bentoMenuSettings
func bentoMenuSettings() {
	defer crash.Recover("choosing Settings in the menu")
	settingsChosen()
}

//export bentoMenuNewSpace
func bentoMenuNewSpace() {
	defer crash.Recover("choosing New Space in the menu")
	newSpaceChosen()
}

//export bentoMenuWatchDemo
func bentoMenuWatchDemo() {
	defer crash.Recover("choosing Watch the Demo in the menu")
	watchDemoChosen()
}

//export bentoMenuSetUp
func bentoMenuSetUp() {
	defer crash.Recover("choosing Set Up bento with the Concierge in the menu")
	setUpChosen()
}
