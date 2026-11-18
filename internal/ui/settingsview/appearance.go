package settingsview

import "github.com/ThreeDotsLabs/bento/internal/core"

func AppearanceKey(saved string) string {
	if saved == "" {
		return core.AppearanceAuto
	}
	return saved
}

func terminalColoursKey(saved string) string {
	if saved == "" {
		return core.TerminalColoursMatch
	}
	return saved
}
