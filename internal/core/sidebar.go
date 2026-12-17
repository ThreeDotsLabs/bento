package core

import (
	"fmt"
	"slices"
)

type SetSidebarWindow struct {
	Window string
	Off    bool
	ByHand bool
}

func (SetSidebarWindow) isCommand() {}

const SidebarWindowKind = "sidebar-window"

const SidebarUndoFor = FeedbackUndoFor

func (s Settings) InSidebar(key string) bool { return !slices.Contains(s.SidebarOff, key) }

func (a *applier) applySidebar(cmd Command) error {
	c, ok := cmd.(SetSidebarWindow)
	if !ok {
		return ErrUnknownCommand
	}
	w, ok := sizedWindowOfKey(c.Window)
	if !ok {
		return fmt.Errorf("no tool window %q", c.Window)
	}
	if a.s.Settings.InSidebar(c.Window) != c.Off {
		return nil
	}
	if c.Off {
		a.s.Settings.SidebarOff = append(a.s.Settings.SidebarOff, c.Window)
	} else {
		a.s.Settings.SidebarOff = slices.DeleteFunc(slices.Clone(a.s.Settings.SidebarOff), func(k string) bool { return k == c.Window })
		if len(a.s.Settings.SidebarOff) == 0 {
			a.s.Settings.SidebarOff = nil
		}
	}
	a.emit(SettingsChanged{})
	if c.Off && c.ByHand {
		return a.apply(AddNotice{Notice: Notice{Kind: SidebarWindowKind, Info: true, Title: w.Title + " is off the sidebar",
			Body: "Settings › General", Until: a.now.Add(SidebarUndoFor),
			Actions: []NoticeAction{{Label: "Undo", Cmd: SetSidebarWindow{Window: c.Window}}}}})
	}
	return nil
}

func sizedWindowOfKey(key string) (SizedWindow, bool) {
	i := slices.IndexFunc(SizedWindows, func(w SizedWindow) bool { return w.Key == key })
	if i < 0 {
		return SizedWindow{}, false
	}
	return SizedWindows[i], true
}

func SidebarOrder() []SizedWindow {
	out := slices.Clone(SizedWindows)
	slices.SortStableFunc(out, func(a, b SizedWindow) int { return slices.Index(Docks, a.Dock) - slices.Index(Docks, b.Dock) })
	return out
}
