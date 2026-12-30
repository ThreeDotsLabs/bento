package appmenu

import (
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

var restart struct {
	sync.Mutex
	fn func()
}

const RestartTitle = "Restart bento"

func AddRestart(fn func()) {
	restart.Lock()
	restart.fn = fn
	restart.Unlock()
	addRestart()
}

func chosen() {
	restart.Lock()
	fn := restart.fn
	restart.Unlock()
	if fn != nil {
		crash.Go("running a menu action", fn)
	}
}

var quit struct {
	sync.Mutex
	fn func()
}

func AddQuit(fn func()) {
	quit.Lock()
	quit.fn = fn
	quit.Unlock()
	addQuit()
}

func quitChosen() {
	quit.Lock()
	fn := quit.fn
	quit.Unlock()
	if fn != nil {
		crash.Go("running a menu action", fn)
	}
}

const QuitAndStopTitle = "Quit and Stop All Agents"

var quitAndEnd struct {
	sync.Mutex
	fn func()
}

func AddQuitAndStop(fn func()) {
	quitAndEnd.Lock()
	quitAndEnd.fn = fn
	quitAndEnd.Unlock()
	addQuitAndEnd(QuitAndStopTitle)
}

func quitAndEndChosen() {
	quitAndEnd.Lock()
	fn := quitAndEnd.fn
	quitAndEnd.Unlock()
	if fn != nil {
		crash.Go("running a menu action", fn)
	}
}

var rebuild struct {
	sync.Mutex
	build, update func()
}

func AddRebuild(build, update func()) {
	rebuild.Lock()
	rebuild.build, rebuild.update = build, update
	rebuild.Unlock()
	addRebuild(build != nil)
}

func rebuildChosen(i int) {
	rebuild.Lock()
	fn := rebuild.build
	if i == 1 {
		fn = rebuild.update
	}
	rebuild.Unlock()
	if fn != nil && (i == 0 || i == 1) {
		crash.Go("running a menu action", fn)
	}
}

type Appearance struct{ Key, Title string }

var appearance struct {
	sync.Mutex
	choices []Appearance
	fn      func(key string)
}

func AddAppearance(choices []Appearance, fn func(key string)) {
	appearance.Lock()
	appearance.choices, appearance.fn = choices, fn
	appearance.Unlock()
	titles := make([]string, len(choices))
	for i, c := range choices {
		titles[i] = c.Title
	}
	if len(titles) > 0 {
		addAppearance(titles)
	}
}

func TickAppearance(key string) {
	appearance.Lock()
	at := -1
	for i, c := range appearance.choices {
		if c.Key == key {
			at = i
		}
	}
	appearance.Unlock()
	tickAppearance(at)
}

func appearanceChosen(i int) {
	appearance.Lock()
	fn := appearance.fn
	var key string
	if i >= 0 && i < len(appearance.choices) {
		key = appearance.choices[i].Key
	}
	appearance.Unlock()
	if fn != nil && key != "" {
		crash.Go("changing the appearance", func() { fn(key) })
	}
}

var undo struct {
	sync.Mutex
	fn func()
}

func AddUndo(fn func()) {
	undo.Lock()
	undo.fn = fn
	undo.Unlock()
	addUndo()
}

func SetUndo(title string, shown, enabled bool) { setUndo(title, shown, enabled) }

func undoChosen() {
	undo.Lock()
	fn := undo.fn
	undo.Unlock()
	if fn != nil {
		crash.Go("running a menu action", fn)
	}
}

var settings struct {
	sync.Mutex
	fn func(byKey bool)
}

const SettingsTitle = "Settings…"

func AddSettings(fn func(byKey bool)) {
	settings.Lock()
	settings.fn = fn
	settings.Unlock()
	addSettings()
}

func settingsChosen(byKey bool) {
	settings.Lock()
	fn := settings.fn
	settings.Unlock()
	if fn != nil {
		crash.Go("running a menu action", func() { fn(byKey) })
	}
}

var newSpace struct {
	sync.Mutex
	fn func()
}

const NewSpaceTitle = "New Space…"

func AddNewSpace(fn func()) {
	newSpace.Lock()
	newSpace.fn = fn
	newSpace.Unlock()
	addNewSpace()
}

func newSpaceChosen() {
	newSpace.Lock()
	fn := newSpace.fn
	newSpace.Unlock()
	if fn != nil {
		crash.Go("running a menu action", fn)
	}
}

var watchDemo struct {
	sync.Mutex
	fn func()
}

const WatchDemoTitle = "Watch the Demo…"

func AddHelp(fn func()) {
	watchDemo.Lock()
	watchDemo.fn = fn
	watchDemo.Unlock()
	addHelp()
}

func watchDemoChosen() {
	watchDemo.Lock()
	fn := watchDemo.fn
	watchDemo.Unlock()
	if fn != nil {
		crash.Go("running a menu action", fn)
	}
}

var setUp struct {
	sync.Mutex
	fn func()
}

const SetUpTitle = "Set Up bento with the Concierge…"

func AddSetUp(fn func()) {
	setUp.Lock()
	setUp.fn = fn
	setUp.Unlock()
	addSetUp()
}

func SetSetUp(why string) { setSetUp(why) }

func setUpChosen() {
	setUp.Lock()
	fn := setUp.fn
	setUp.Unlock()
	if fn != nil {
		crash.Go("running a menu action", fn)
	}
}

var star struct {
	sync.Mutex
	fn func()
}

const StarTitle = "Star bento on GitHub…"

func AddStar(fn func()) {
	star.Lock()
	star.fn = fn
	star.Unlock()
	addStar()
}

func starChosen() {
	star.Lock()
	fn := star.fn
	star.Unlock()
	if fn != nil {
		crash.Go("running a menu action", fn)
	}
}

var keys struct {
	sync.Mutex
	fn func()
}

const KeyboardShortcutsTitle = "Keyboard Shortcuts"

func AddKeyboardShortcuts(fn func()) {
	keys.Lock()
	keys.fn = fn
	keys.Unlock()
	addKeyboardShortcuts()
}

func keysChosen() {
	keys.Lock()
	fn := keys.fn
	keys.Unlock()
	if fn != nil {
		crash.Go("running a menu action", fn)
	}
}

var feedback struct {
	sync.Mutex
	fn    func()
	title string
}

const WhatsNewTitle = "What's New"

var whatsNew struct {
	sync.Mutex
	fn func()
}

func AddWhatsNew(fn func()) {
	whatsNew.Lock()
	whatsNew.fn = fn
	whatsNew.Unlock()
	addWhatsNew()
}

func whatsNewChosen() {
	whatsNew.Lock()
	fn := whatsNew.fn
	whatsNew.Unlock()
	if fn != nil {
		crash.Go("running a menu action", fn)
	}
}

const InstallCommandTitle = "Install the bento Command…"

var installCommand struct {
	sync.Mutex
	fn func()
}

func AddInstallCommand(fn func()) {
	installCommand.Lock()
	installCommand.fn = fn
	installCommand.Unlock()
	addInstallCommand()
}

func ShowInstallCommand(shown bool) { showInstallCommand(shown) }

func installCommandChosen() {
	installCommand.Lock()
	fn := installCommand.fn
	installCommand.Unlock()
	if fn != nil {
		crash.Go("running a menu action", fn)
	}
}

const DocsTitle = "bento Docs"

var docs struct {
	sync.Mutex
	fn func()
}

func AddDocs(fn func()) {
	docs.Lock()
	docs.fn = fn
	docs.Unlock()
	addDocs()
}

func docsChosen() {
	docs.Lock()
	fn := docs.fn
	docs.Unlock()
	if fn != nil {
		crash.Go("running a menu action", fn)
	}
}

const (
	ShareFeedbackTitle      = "Share Feedback…"
	ShareFeedbackDraftTitle = "Share Feedback… (Draft)"
)

func AddShareFeedback(fn func()) {
	feedback.Lock()
	feedback.fn = fn
	feedback.Unlock()
	addShareFeedback()
}

func SetShareFeedbackDraft(draft bool) {
	title := ShareFeedbackTitle
	if draft {
		title = ShareFeedbackDraftTitle
	}
	feedback.Lock()
	same := feedback.title == title
	feedback.title = title
	feedback.Unlock()
	if !same {
		setShareFeedback(title)
	}
}

func feedbackChosen() {
	feedback.Lock()
	fn := feedback.fn
	feedback.Unlock()
	if fn != nil {
		crash.Go("running a menu action", fn)
	}
}

var secure struct {
	sync.Mutex
	toggle, off func()
}

const (
	SecureEntryTitle   = "Secure Keyboard Entry"
	TurnOffSecureTitle = "Turn Off Secure Input Now"
)

func AddSecureInput(toggle, off func()) {
	secure.Lock()
	secure.toggle, secure.off = toggle, off
	secure.Unlock()
	addSecure()
}

func SetSecureInput(ticked, held bool, why string) { setSecure(ticked, held, why) }

func secureChosen(off bool) {
	secure.Lock()
	fn := secure.toggle
	if off {
		fn = secure.off
	}
	secure.Unlock()
	if fn != nil {
		crash.Go("running a menu action", fn)
	}
}

var awake struct {
	sync.Mutex
	toggle func()
}

func AddKeepAwake(title string, toggle func()) {
	awake.Lock()
	awake.toggle = toggle
	awake.Unlock()
	addAwake(title)
}

func SetKeepAwake(ticked bool) { setAwake(ticked) }

func awakeChosen() {
	awake.Lock()
	fn := awake.toggle
	awake.Unlock()
	if fn != nil {
		crash.Go("running a menu action", fn)
	}
}
