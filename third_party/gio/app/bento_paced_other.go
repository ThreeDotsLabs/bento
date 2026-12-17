// SPDX-License-Identifier: Unlicense OR MIT

//go:build !darwin || ios || nometal

package app

import "time"

// SetPaced shows frames at a set time after their refresh (bento): only
// macOS's Metal window can; elsewhere frames are shown as they are.
func SetPaced(on bool) {}

func pacedNow(now time.Time) time.Time { return now }
