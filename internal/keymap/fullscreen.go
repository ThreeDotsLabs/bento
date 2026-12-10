package keymap

func (k Keymap) LeftToFullScreen(a Action) bool {
	if a != KeyboardShortcuts && a != KeyboardShortcutsKey {
		return false
	}
	c := k.bindings[a]
	return !c.IsZero() && !c.Prefix && c.Mods == 0
}
