package ui

import (
	"slices"

	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type footEntry struct {
	id         string
	keys       []key.Name
	cmdRet     bool
	action     keymap.Action
	alsoAction keymap.Action
	alsoLit    func(u *UI) bool
	word       string
	wordOf     func(u *UI) string
	lit        func(u *UI) bool
	press      func(u *UI)
}

type footSpec struct {
	dialogs []uiview.DialogKind
	popups  []uiview.PopupKind
	modal   string
	entries []footEntry
	own     string
	none    string
}

var (
	footTab    = footEntry{id: "tab", keys: []key.Name{key.NameTab}, word: "Next"}
	footSpace  = footEntry{id: "space", keys: []key.Name{key.NameSpace}, word: "Press"}
	footChoose = footEntry{id: "choose", keys: []key.Name{key.NameLeftArrow, key.NameRightArrow}, word: "Choose"}
	footPick   = footEntry{id: "pick", keys: []key.Name{key.NameUpArrow, key.NameDownArrow}, word: "Choose"}
	footOpen   = footEntry{id: "open", keys: []key.Name{key.NameDownArrow}, word: "Open"}
	footScroll = footEntry{id: "scroll", keys: []key.Name{key.NameUpArrow, key.NameDownArrow}, word: "Scroll"}
)

func footEsc(word string) footEntry {
	return footEntry{id: "esc", keys: []key.Name{key.NameEscape}, word: word, press: (*UI).Escape}
}

func footEscOrClose(word string) footEntry {
	e := footEsc(word)
	e.alsoAction = keymap.CloseTab
	return e
}

var footSettingsEsc = footEntry{id: "esc", keys: []key.Name{key.NameEscape}, wordOf: (*UI).settingsEscWord, press: (*UI).Escape,
	alsoAction: keymap.CloseTab, alsoLit: func(u *UI) bool { return u.settingsBackWord() == "" }}

var signInFootEsc = func() footEntry {
	e := footEsc("Cancel")
	e.lit = func(u *UI) bool { return !u.signInTermLive() }
	return e
}()

func footReturn(word string) footEntry {
	return footEntry{id: "return", keys: []key.Name{key.NameReturn}, word: word}
}

const (
	footNoFoot      = "a list or a field and nothing under it: there is no foot to say them in, and a line of keys would be a row the sheet grows by"
	footEnds        = "it shows what is being stopped and ends by itself: no key does anything in it"
	footInPlace     = "a field in place of the name it renames: no foot; Return and Esc are the field's, as in any field"
	footAnyoneTries = "the arrows scroll it and Esc closes it, which anyone tries; its buttons are drawn"
	footTaken       = "its foot's one line is taken by what the foot has to say, and its buttons carry their keys"
	footOnButtons   = "its buttons carry their keys (the main button's, the platform's chord and Esc): a line would say Cancel twice"
)

var footPlaces = map[string]footSpec{
	"settings": {dialogs: []uiview.DialogKind{uiview.DialogSettings, uiview.DialogSpaceSettings}, entries: []footEntry{
		footTab, footSpace, footChoose, footOpen, footSettingsEsc,
	}},
	"new-space": {dialogs: []uiview.DialogKind{uiview.DialogNewSpace}, entries: []footEntry{
		footTab, footSpace,
		{id: "return", keys: []key.Name{key.NameReturn}, word: "Create", lit: func(u *UI) bool { return u.dialog != nil && !u.dialog.off }},
		footEsc("Cancel"),
	}},
	"new-space-folders": {dialogs: []uiview.DialogKind{uiview.DialogNewSpace}, entries: []footEntry{
		footTab, footPick,
		{id: "return", keys: []key.Name{key.NameReturn}, word: "Create", lit: func(u *UI) bool { return u.dialog != nil && !u.dialog.off }},
		footEsc("Cancel"),
	}},
	"confirm-native": {dialogs: []uiview.DialogKind{uiview.DialogConfirm}, entries: []footEntry{
		footTab, footSpace, footEsc("Cancel"),
	}},
	"confirm":    {dialogs: []uiview.DialogKind{uiview.DialogConfirm, uiview.DialogSandboxMove}, none: footOnButtons},
	"create-pr":  {dialogs: []uiview.DialogKind{uiview.DialogCreatePR}, own: "prFooterNote"},
	"pr-exists":  {dialogs: []uiview.DialogKind{uiview.DialogCreatePR}, entries: []footEntry{footTab, footSpace, footEsc("Close")}},
	"github":     {dialogs: []uiview.DialogKind{uiview.DialogGitHubLogin}, entries: []footEntry{footTab, footSpace, footEsc("Cancel")}},
	"mark":       {dialogs: []uiview.DialogKind{uiview.DialogMark}, entries: []footEntry{footTab, footSpace, footPick, footEsc("Cancel")}},
	"shown-only": {dialogs: []uiview.DialogKind{uiview.DialogSandboxPlan, uiview.DialogMCPCalls, uiview.DialogSandboxCompare}, entries: []footEntry{footEsc("Close")}},
	"push": {dialogs: []uiview.DialogKind{uiview.DialogPush}, entries: []footEntry{
		footTab, footSpace, footReturn("Push"), footEsc("Cancel"),
	}},
	"move-changes": {dialogs: []uiview.DialogKind{uiview.DialogMoveChanges}, entries: []footEntry{footTab, footSpace, footEsc("Cancel")}},
	"add-remote":   {dialogs: []uiview.DialogKind{uiview.DialogAddRemote}, entries: []footEntry{footTab, footReturn("Add Remote"), footEsc("Cancel")}},
	"run-workflow": {dialogs: []uiview.DialogKind{uiview.DialogRunWorkflow}, entries: []footEntry{footTab, footSpace, footReturn("Run Workflow"), footEsc("Cancel")}},
	"new-issue": {dialogs: []uiview.DialogKind{uiview.DialogNewIssue}, entries: []footEntry{
		footTab, footEsc("Cancel"),
	}},
	"picker": {dialogs: []uiview.DialogKind{uiview.DialogPicker}, entries: []footEntry{footTab, footSpace, footEsc("Cancel")}},

	"ask": {modal: "sheet", entries: []footEntry{
		footChoose, footTab, footSpace, footEsc("Close"),
	}},
	"start":        {modal: "sheet", entries: []footEntry{footTab, footSpace, footEsc("Cancel")}},
	"usage-while":  {modal: "sheet", entries: []footEntry{footTab, footSpace, footEsc("Cancel")}},
	"sign-in":      {modal: "sign-in", entries: []footEntry{footTab, footSpace, signInFootEsc}},
	"plan-sign-in": {modal: "sign-in", entries: []footEntry{footTab, footSpace, footEsc("Close")}},
	"remenv-ssh":   {modal: "remote environment", entries: []footEntry{footTab, footEsc("Cancel")}},
	"remenv-ask":   {modal: "remote environment", own: "layoutRemEnvAsk"},
	"remenv-add":   {modal: "remote environment", own: "layoutAddRemEnv"},
	"capture":      {modal: "dialog", own: "captureBody"},
	"secret":       {modal: "dialog", entries: []footEntry{footTab, footSpace, footEsc("Back to Secrets")}},
	"stopping":     {modal: "stopping", none: footEnds},
	"quit-wait":    {modal: "quit-wait", entries: []footEntry{{id: "esc", keys: []key.Name{key.NameEscape}, wordOf: dontQuitLabel, press: (*UI).Escape}}},
	"rename":       {modal: "rename", none: footInPlace},

	"info":          {popups: []uiview.PopupKind{uiview.PopupInfo}, none: footAnyoneTries},
	"budget":        {popups: []uiview.PopupKind{uiview.PopupBudget}, entries: []footEntry{footTab, footReturn("Set Budget"), footEsc("Cancel")}},
	"submit-review": {popups: []uiview.PopupKind{uiview.PopupSubmitReview}, entries: []footEntry{footTab, footEsc("Cancel")}},

	"switcher":      {popups: []uiview.PopupKind{uiview.PopupSwitcher}, own: "layoutSwitcher"},
	"search":        {popups: []uiview.PopupKind{uiview.PopupSearch}, own: "SearchFoot"},
	"new-tab":       {popups: []uiview.PopupKind{uiview.PopupNewTab}, own: "layoutNewTabChooser"},
	"recent":        {popups: []uiview.PopupKind{uiview.PopupRecent}, own: "recentFooter"},
	"goto-file":     {popups: []uiview.PopupKind{uiview.PopupGotoFile}, own: "layoutGotoFile"},
	"find-in-files": {popups: []uiview.PopupKind{uiview.PopupFindInFiles}, own: "popupFoot"},
	"scratch":       {popups: []uiview.PopupKind{uiview.PopupScratch}, own: "layoutScratchPicker"},
	"nav-chooser":   {popups: []uiview.PopupKind{uiview.PopupNavChooser}, own: "LayoutNavChooser"},
	"link-pick":     {popups: []uiview.PopupKind{uiview.PopupLinkPick}, own: "linkPickPanel"},
	"vim-help":      {popups: []uiview.PopupKind{uiview.PopupVimHelp}, own: "LayoutVimHelp"},
	"new":           {popups: []uiview.PopupKind{uiview.PopupNew}, own: "layoutNewList"},
	"cpu":           {popups: []uiview.PopupKind{uiview.PopupCPU}, own: "cpuPanelBody"},
	"overview-new":  {popups: []uiview.PopupKind{uiview.PopupOverviewNew}, own: "layoutOverviewNew"},
	"keys":          {popups: []uiview.PopupKind{uiview.PopupKeys}, own: "keysFoot"},

	"batch":  {popups: []uiview.PopupKind{uiview.PopupBatch}, none: footTaken},
	"outbox": {popups: []uiview.PopupKind{uiview.PopupOutbox}, none: footTaken},
	"no-foot": {popups: []uiview.PopupKind{
		uiview.PopupUsage, uiview.PopupBatchHelp, uiview.PopupGotoLine, uiview.PopupSymbols,
		uiview.PopupHistory, uiview.PopupNewName, uiview.PopupForwards,
	}, none: footNoFoot},
}

func (u *UI) footOf(place string) []kit.FootKey {
	spec, ok := footPlaces[place]
	if !ok {
		return nil
	}
	km := u.Km()
	out := make([]kit.FootKey, 0, len(spec.entries))
	for _, e := range spec.entries {
		k := kit.FootKey{ID: e.id, Word: e.word, Press: e.press != nil, Dim: e.lit != nil && !e.lit(u)}
		if e.wordOf != nil {
			k.Word = e.wordOf(u)
		}
		switch {
		case e.cmdRet:
			k.Keys = keymap.Chord{Mods: keymap.Shortcut(), Name: key.NameReturn}.String()
		case e.action != "":
			k.Keys = km.Hint(e.action)
		default:
			k.Keys = kit.FootKeyOf("", "", e.keys...).Keys
		}
		if e.alsoAction != "" && (e.alsoLit == nil || e.alsoLit(u)) {
			k.Keys += " " + km.Hint(e.alsoAction)
		}
		out = append(out, k)
	}
	if place == "settings" {
		out = u.settingsFootKeys(out)
	}
	escFixed := false
	for _, e := range spec.entries {
		if e.id == "esc" {
			escFixed = e.wordOf == nil && e.alsoAction == ""
		}
	}
	return slices.DeleteFunc(u.footInGroup(out), func(k kit.FootKey) bool { return footGuessable(k, escFixed) })
}

func (u *UI) settingsFootKeys(keys []kit.FootKey) []kit.FootKey {
	arrows := func(names ...key.Name) string { return kit.FootKeyOf("", "", names...).Keys }
	choose, open := kit.FootKey{ID: "choose"}, kit.FootKey{ID: "open"}
	switch {
	case u.remEnvRowKeyed():
		choose.Keys, choose.Word = arrows(key.NameUpArrow, key.NameDownArrow), "Move"
		open.Keys, open.Word = arrows(key.NameRightArrow), "Open"
	case u.keysOnSearch && u.Settings.Find.HasHits():
		choose.Keys, choose.Word = arrows(key.NameUpArrow, key.NameDownArrow), "Choose"
	case u.keysOnSearch:
		open.Keys, open.Word = arrows(key.NameDownArrow), "Pages"
	case u.keysOnMenu:
		open.Keys, open.Word = arrows(key.NameDownArrow), "Open"
	case u.RingGroup().In:
		choose.Keys, choose.Word = arrows(key.NameLeftArrow, key.NameRightArrow), "Choose"
	}
	out := make([]kit.FootKey, 0, len(keys))
	for _, k := range keys {
		switch k.ID {
		case "choose":
			k = choose
		case "open":
			k = open
		}
		if k.Word != "" {
			out = append(out, k)
		}
	}
	return out
}

func footGuessable(k kit.FootKey, escFixed bool) bool {
	switch k.ID {
	case "tab":
		return k.Word == "Next"
	case "space":
		return k.Word == "Press"
	case "return":
		return true
	case "esc":
		return escFixed && (k.Word == "Cancel" || k.Word == "Close")
	}
	return false
}

func (u *UI) footInGroup(keys []kit.FootKey) []kit.FootKey {
	g := u.RingGroup()
	if !g.In {
		return keys
	}
	word, arrows := "Choose", kit.FootKeyOf("", "", key.NameLeftArrow, key.NameRightArrow).Keys
	if g.Vertical {
		arrows = kit.FootKeyOf("", "", key.NameUpArrow, key.NameDownArrow).Keys
	}
	if g.Arrows == kit.ArrowMoves {
		word = "Move"
	}
	at, space := -1, -1
	for i, k := range keys {
		switch k.ID {
		case "choose", "pick":
			at = i
		case "space":
			space = i
		}
	}
	switch {
	case at >= 0:
		keys[at].Word = word
		if g.Arrows == kit.ArrowMoves {
			keys[at].Keys = arrows
		}
	case space >= 0:
		keys = slices.Insert(keys, space, kit.FootKey{ID: "choose", Keys: arrows, Word: word})
		space++
	}
	if g.Arrows == kit.ArrowMoves && space >= 0 {
		keys[space].Word = "Set"
	}
	return keys
}

func (u *UI) footPress(place, id string) {
	for _, e := range footPlaces[place].entries {
		if e.id == id && e.press != nil && (e.lit == nil || e.lit(u)) {
			e.press(u)
			return
		}
	}
	if id == "esc" && len(footPlaces[place].entries) == 0 {
		u.Escape()
	}
}

func (d *dialogState) footPlace() string {
	switch d.kind {
	case uiview.DialogNewSpace:
		if len(d.project.shown) > 0 {
			return "new-space-folders"
		}
		return "new-space"
	case uiview.DialogConfirm:
		return "confirm-native"
	case uiview.DialogCreatePR:
		return "pr-exists"
	case uiview.DialogGitHubLogin:
		return "github"
	case uiview.DialogMark:
		return "mark"
	case uiview.DialogSandboxPlan, uiview.DialogMCPCalls, uiview.DialogSandboxCompare:
		return "shown-only"
	case uiview.DialogMoveChanges:
		return "move-changes"
	case uiview.DialogAddRemote:
		return "add-remote"
	case uiview.DialogRunWorkflow:
		return "run-workflow"
	case uiview.DialogNewIssue:
		return "new-issue"
	case uiview.DialogPicker:
		return "picker"
	}
	return ""
}
