package ui

func (u *UI) Readable() bool {
	return u.windowFocused && u.Modal() == ""
}
