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

//export bentoMenuQuitAndEnd
func bentoMenuQuitAndEnd() {
	defer crash.Recover("choosing Quit and Stop All Agents in the menu")
	quitAndEndChosen()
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
func bentoMenuSettings(byKey C.int) {
	defer crash.Recover("choosing Settings in the menu")
	settingsChosen(byKey != 0)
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

//export bentoMenuKeys
func bentoMenuKeys() {
	defer crash.Recover("choosing Keyboard Shortcuts in the menu")
	keysChosen()
}

//export bentoMenuWhatsNew
func bentoMenuWhatsNew() {
	defer crash.Recover("choosing What's New in the menu")
	whatsNewChosen()
}

//export bentoMenuInstallCommand
func bentoMenuInstallCommand() {
	defer crash.Recover("choosing Install the bento Command in the menu")
	installCommandChosen()
}

//export bentoMenuDocs
func bentoMenuDocs() {
	defer crash.Recover("choosing bento Docs in the menu")
	docsChosen()
}

//export bentoMenuFeedback
func bentoMenuFeedback() {
	defer crash.Recover("choosing Share Feedback in the menu")
	feedbackChosen()
}

//export bentoMenuStar
func bentoMenuStar() {
	defer crash.Recover("choosing Star bento on GitHub in the menu")
	starChosen()
}

//export bentoMenuSetUp
func bentoMenuSetUp() {
	defer crash.Recover("choosing Set Up bento with the Concierge in the menu")
	setUpChosen()
}

//export bentoMenuSecure
func bentoMenuSecure(off C.int) {
	defer crash.Recover("choosing a secure input item in the menu")
	secureChosen(off != 0)
}

//export bentoMenuAwake
func bentoMenuAwake() {
	defer crash.Recover("choosing Keep This Mac Awake in the menu")
	awakeChosen()
}
