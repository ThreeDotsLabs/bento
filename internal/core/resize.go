package core

import (
	"fmt"
	"slices"
	"strings"
)

func ClampSidebarWidth(right bool, w int) int {
	if right {
		return min(max(w, MinRightSidebarWidth), MaxRightSidebarWidth)
	}
	return min(max(w, MinSidebarWidth), MaxSidebarWidth)
}

func ClampTopHeight(h int) int { return max(h, 1) }

func ClampSplitRatio(r float64) float64 { return min(max(r, MinSplitRatio), MaxSplitRatio) }

func PaneSplit(layout LayoutNode, pane ID, horizontal bool) (path []int, kid int, ok bool) {
	var walk func(n LayoutNode, at []int) bool
	walk = func(n LayoutNode, at []int) bool {
		if n.IsLeaf() {
			return n.Pane == pane
		}
		for i, kidNode := range n.Kids {
			if !walk(kidNode, append(at[:len(at):len(at)], i)) {
				continue
			}
			if !ok && (n.Dir != SplitV) == horizontal {
				path, kid, ok = append([]int(nil), at...), i, true
			}
			return true
		}
		return false
	}
	walk(layout, nil)
	return path, kid, ok
}

type SizedWindow struct {
	Key, Title, Dock string
}

var SizedWindows = []SizedWindow{
	{"spaces", "Spaces", DockLeftTop},
	{"agents", "Agents", DockLeftBottom},
	{"commit", "Commit", DockLeftBottom},
	{"branch", "Branch", DockLeftBottom},
	{"pulls", "Pull Requests", DockLeftBottom},
	{"find-window", "Find", DockBottomRight},
	{"files", "Worktree", DockRightTop},
	{"concierge", "Concierge", DockRightTop},
	{"compose", "Compose", DockRightTop},
	{TerminalWindowKey, TerminalName, DockBottomLeft},
}

func FindSizedWindow(name string) (SizedWindow, bool) {
	name = strings.TrimSpace(name)
	i := slices.IndexFunc(SizedWindows, func(w SizedWindow) bool {
		return strings.EqualFold(w.Key, name) || strings.EqualFold(w.Title, name)
	})
	if i < 0 {
		return SizedWindow{}, false
	}
	return SizedWindows[i], true
}

type WindowColumn struct {
	Window SizedWindow
	Dock   string
	Open   bool
	Right  bool
	InRow  bool
	Upper  bool
	Other  string
}

func (s *State) WindowColumnOf(w SizedWindow) WindowColumn {
	dock := w.Dock
	for _, p := range s.ToolWindows {
		if p.Window == w.Key && slices.Contains(Docks, p.Dock) {
			dock = p.Dock
		}
	}
	open := s.OpenToolWindows
	if open == nil {
		open = []string{"spaces", "agents"}
	}
	c := WindowColumn{Window: w, Dock: dock, Open: slices.Contains(open, w.Key)}
	c.InRow = dock == DockBottomLeft || dock == DockBottomRight
	c.Right = dock == DockRightTop || dock == DockRightBottom || dock == DockBottomRight
	c.Upper = dock == DockLeftTop || dock == DockRightTop
	other := map[string]string{DockLeftTop: DockLeftBottom, DockLeftBottom: DockLeftTop, DockRightTop: DockRightBottom, DockRightBottom: DockRightTop, DockBottomLeft: DockBottomRight, DockBottomRight: DockBottomLeft}[dock]
	for _, o := range SizedWindows {
		if o.Key == w.Key || !slices.Contains(open, o.Key) {
			continue
		}
		od := o.Dock
		for _, p := range s.ToolWindows {
			if p.Window == o.Key && slices.Contains(Docks, p.Dock) {
				od = p.Dock
			}
		}
		if other != "" && od == other {
			c.Other = o.Title
		}
	}
	return c
}

func (s *State) ColumnWidth(right bool) int {
	if !right {
		return s.Sidebar.Width
	}
	if w := s.RightSidebar.Width; w > 0 {
		return w
	}
	return DefaultRightSidebarWidth
}

func SetColumnWidth(right bool, w int) Command {
	if right {
		return SetRightSidebarWidth{Width: w}
	}
	return SetSidebarWidth{Width: w}
}

func SetColumnTopHeight(right bool, h int) Command {
	if right {
		return SetRightTopHeight{Height: h}
	}
	return SetSpacesHeight{Height: h}
}

func (s *State) ColumnTopHeight(right bool) int {
	if right {
		return s.RightSidebar.TopHeight
	}
	return s.Sidebar.SpacesHeight
}

func PaneShare(ratio float64, kid int) float64 {
	if kid == 1 {
		return 1 - ratio
	}
	return ratio
}

func SplitRatioFor(share float64, kid int) float64 {
	if kid == 1 {
		return 1 - share
	}
	return share
}

func ErrWindowClosed(title string) error {
	return fmt.Errorf("%s is closed: its size is the window's own once it shows. Ask the user to open it (its strip button), then set it", title)
}
