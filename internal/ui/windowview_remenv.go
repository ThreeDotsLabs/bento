package ui

import (
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) AgentSrc() windowview.AgentSource { return u.agentSrc }

func (u *UI) Buttons() pointer.Buttons { return u.buttons }

func (u *UI) CornerPane() core.ID { return u.cornerPane }

func (u *UI) InField() bool { return u.inField }

func (u *UI) KeyAnswered() key.Name { return u.keyAnswered }

func (u *UI) KeyAt() time.Time { return u.keyAt }

func (u *UI) KeyRepeat() bool { return u.keyRepeat }

func (u *UI) LinksPending() bool { return u.linksPending }

func (u *UI) NavAsked() bool { return u.navAsked }

func (u *UI) NetworkShut() map[core.ID]int { return u.networkShut }

func (u *UI) NoticesHeight() int { return u.noticesHeight }

func (u *UI) RightOfMain() int { return u.rightOfMain }

func (u *UI) OpenMenus() []*menus.Menu { return u.openMenus }

func (u *UI) Pinch() func() float32 { return u.pinch }

func (u *UI) Rows() map[core.ID]*windowview.RowState { return u.rows }

func (u *UI) ScratchesOpen() bool { return u.scratchesOpen }
