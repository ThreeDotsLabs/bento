package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type (
	Terminal            = uiview.Terminal
	ChangesSource       = uiview.ChangesSource
	EditorSource        = uiview.EditorSource
	PullSource          = uiview.PullSource
	SpaceSettingsSource = uiview.SpaceSettingsSource
	ShellLookup         = uiview.ShellLookup
	Presentation        = uiview.Presentation
	Sink                = uiview.Sink
	CrashInfo           = uiview.CrashInfo
	UnsavedFile         = codeview.UnsavedFile
)

const AutosaveIdle = uiview.AutosaveIdle

type NotifyState = settingsview.NotifyState

const (
	NotifyFallback = settingsview.NotifyFallback
	NotifyAllowed  = settingsview.NotifyAllowed
	NotifyDenied   = settingsview.NotifyDenied
	NotifyPending  = settingsview.NotifyPending
	NotifyRefused  = settingsview.NotifyRefused
	NotifyNoBundle = settingsview.NotifyNoBundle
)
