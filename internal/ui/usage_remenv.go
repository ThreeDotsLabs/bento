package ui

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) FocusArea() uiview.FocusArea { return u.focusArea }

func (u *UI) Now() time.Time { return u.now }

func (u *UI) State() *core.State { return u.state }
