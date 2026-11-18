package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) AccountsSrc() uiview.AccountsSource { return u.accountsSrc }

func (u *UI) AskHead() *uiview.AskHeadParts { return u.askHead }

func (u *UI) BodyTop() int { return u.bodyTop }

func (u *UI) Cards() map[core.ID]*shipview.CardWidgets { return u.cards }

func (u *UI) Crash() uiview.CrashInfo { return u.crash }

func (u *UI) FrameN() uint64 { return u.frameN }

func (u *UI) InProposal() bool { return u.inProposal }

func (u *UI) LiveState() *core.State { return u.liveState }

func (u *UI) PrSends() map[core.ID]*uiview.PrSend { return u.prSends }

func (u *UI) TabsBottom() int { return u.tabsBottom }
