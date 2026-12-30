package ui

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/keytally"
)

func (u *UI) maybeKeyTip(a keymap.Action) {
	km := u.Km()
	m := keytally.Moment{Now: u.now, TipsOn: !u.state.Settings.KeyTipsOff, HasKey: km.Hint(a) != "", Covered: u.keyTipCovered()}
	if !keytally.Tip(u.keys.Tally(), a, m) {
		return
	}
	u.offerKeyTip(km, a)
}

func (u *UI) keyTipCovered() bool {
	return u.Modal() != "" || u.state.DemoPlaying || u.balloonUp(core.SuggestKeyTip)
}

func keyTipNotice(km keymap.Keymap, a keymap.Action) core.Notice {
	info, _ := keymap.Lookup(a)
	n := core.Notice{Kind: core.KeyTipNotice, Info: true, Line: core.NoticeLinePlain,
		Title:   "Next time, press " + km.Hint(a) + " for " + strings.TrimSuffix(info.Label, "…"),
		Actions: []core.NoticeAction{{Label: "Turn Off Key Tips", InDots: true, Cmd: core.SetKeyTips{On: false, FromTip: true}}}}
	if k := km.Hint(keymap.KeyboardShortcuts); k != "" {
		n.Body = k + " lists every key"
	}
	return n
}
