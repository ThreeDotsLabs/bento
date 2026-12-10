package ui

import (
	"time"

	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) SetPendingCopy(text string) { u.pendingCopy = text }

func (u *UI) SetFocusedTab(id core.ID) { u.main.focusedTab = id }

func (u *UI) SetLastToolWindow(w uiview.ToolWindowID) { u.lastToolWindow = w }

func (u *UI) SetKeyAnswered(k key.Name) { u.keyAnswered = k }

func (u *UI) SetKeyRepeat(on bool) { u.keyRepeat = on }

func (u *UI) SetKeyAt(at time.Time) { u.keyAt = at }

func (u *UI) SetHandsAt(at time.Time) { u.handsAt = at }

func (u *UI) SetLeaveField(on bool) { u.leaveField = on }

func (u *UI) SetInField(on bool) { u.inField = on }

func (u *UI) SetLinksPending(on bool) { u.linksPending = on }

func (u *UI) AddDangerID(id string) { u.dangerIDs = append(u.dangerIDs, id) }

func (u *UI) WindowFocused() bool { return u.windowFocused }

func (u *UI) MorphHost() uiview.MorphHost { return u }
