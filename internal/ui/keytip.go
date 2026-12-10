package ui

import (
	"time"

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
	if err := u.keys.Change(func(t *keytally.Tally) { keytally.Tipped(t, a, u.now) }); err != nil {
		u.keysErr = err
	}
	u.sink.Push(core.AddNotice{Notice: keyTipNotice(km, a, u.now)})
}

func (u *UI) keyTipCovered() bool {
	if u.Modal() != "" || u.state.DemoPlaying {
		return true
	}
	for _, n := range u.state.Notices {
		if !n.Hidden {
			return true
		}
	}
	return false
}

func keyTipNotice(km keymap.Keymap, a keymap.Action, now time.Time) core.Notice {
	info, _ := keymap.Lookup(a)
	n := core.Notice{Kind: core.KeyTipNotice, Info: true, Until: now.Add(core.KeyTipFor),
		Title:   info.Label + " is " + km.Hint(a),
		Actions: []core.NoticeAction{{Label: "Turn Off Key Tips", Cmd: core.SetKeyTips{On: false, FromTip: true}}}}
	if k := km.Hint(keymap.KeyboardShortcuts); k != "" {
		n.Body = "You have every key at hand, to check any time: " + k
	}
	return n
}
