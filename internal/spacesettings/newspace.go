package spacesettings

import "github.com/ThreeDotsLabs/bento/internal/core"

func NewSpaceChange(key, text string) core.SettingChange {
	ch := core.SettingChange{Key: key, Side: core.SideYou, Label: Name(key), Value: text}
	r, ok := Find(key)
	if !ok {
		return ch
	}
	ch.OldLabel, ch.ValueLabel = r.ValueLabel(""), r.ValueLabel(text)
	ch.Direction, ch.Effect = r.Direction("", text).String(), r.EffectOf("", text).Line()
	return ch
}
