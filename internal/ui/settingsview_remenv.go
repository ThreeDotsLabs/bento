package ui

import (
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/telemetry"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) Editors() map[*widget.Editor]bool { return u.editors }

func (u *UI) Look() uiview.Presentation { return u.look }

func (u *UI) AnalyticsRecorder() *analytics.Recorder { return u.analytics }
func (u *UI) AnalyticsOffBy() string                 { return u.analyticsOffBy }
func (u *UI) AnalyticsDir() string                   { return u.analyticsDir }

func (u *UI) NotificationLog() string { return u.notificationLog }

func (u *UI) NotifyState() func() (settingsview.NotifyState, string) { return u.notifyState }

func (u *UI) Sandbox() settingsview.SandboxSource { return u.sandbox }

func (u *UI) SbIcons() uiview.SandboxIcons { return u.sbIcons }

func (u *UI) SpaceCfgReads() func(read func()) { return u.spaceCfgReads }

func (u *UI) SpaceConfig() settingsview.SpaceConfigSource { return u.spaceConfig }

func (u *UI) Startup() *telemetry.Recorder { return u.startup }
