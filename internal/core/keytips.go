package core

import (
	"slices"
	"time"
)

const KeyTipNotice = "key-tip"

const KeyTipFor = 10 * time.Second

type SetKeyTips struct {
	On      bool
	FromTip bool
}

type SetHeldKeys struct {
	On bool
}

type SetKeysAs struct {
	Symbols bool
}

func (a *applier) setKeysAs(c SetKeysAs) error {
	a.s.Settings.KeysAsSymbols = c.Symbols
	a.emit(SettingsChanged{})
	return nil
}

func (a *applier) setKeyTips(c SetKeyTips) error {
	a.s.Settings.KeyTipsOff = !c.On
	a.ownSwitchMoved(SuggestKeyTip)
	a.emit(SettingsChanged{})
	if !c.FromTip || c.On {
		return nil
	}
	if i := slices.IndexFunc(a.s.Notices, func(n Notice) bool { return n.Kind == KeyTipNotice }); i >= 0 {
		a.s.Notices = slices.Delete(a.s.Notices, i, i+1)
		a.emit(NoticesChanged{})
	}
	return a.apply(AddNotice{Notice: Notice{Kind: KeyTipNotice, Info: true, Until: a.now.Add(KeyTipFor),
		Title: "Key tips are off", Body: "Turn them on in Settings › Keymap",
		Actions: []NoticeAction{{Label: "Undo", Cmd: SetKeyTips{On: true}}}}})
}
