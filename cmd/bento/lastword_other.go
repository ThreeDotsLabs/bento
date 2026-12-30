//go:build !darwin

package main

import "github.com/ThreeDotsLabs/bento/internal/notify"

func lastWord(t notify.Toast) {
	_ = notify.NewSystemToaster(macFiles).ToastNow(t)
}
