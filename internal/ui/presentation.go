package ui

type Presentation struct {
	TitleBar, StatusBar bool
	Strips              bool
	Hints               bool
	Account             bool
	BentoNote           bool
}

var Hidden = Presentation{TitleBar: true, StatusBar: true, Strips: true, Hints: true, Account: true, BentoNote: true}

func (u *UI) SetPresentation(p Presentation) { u.look = p }

func (u *UI) ReopenToolWindows() {
	for i := range u.docks.active {
		u.docks.active[i] = twNone
	}
	u.restored = false
}
