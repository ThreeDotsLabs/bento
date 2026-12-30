package settingsview

type NotifyState int

const (
	NotifyFallback NotifyState = iota
	NotifyAllowed
	NotifyDenied
	NotifyPending
	NotifyRefused
	NotifyNoBundle
)
