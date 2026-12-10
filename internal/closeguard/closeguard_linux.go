//go:build linux

package closeguard

import gioapp "gioui.org/app"

const Supported = true

func init() {
	gioapp.SetCloseAsk(mayClose)
}

func guard(uintptr) {}

const HidesApp = false

const ClosesLate = false

func hideApp() {}

func wakeApp() {}
