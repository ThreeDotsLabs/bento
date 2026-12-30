package main

import (
	"log"

	"github.com/ThreeDotsLabs/bento/internal/notify"
)

func lastWord(t notify.Toast) {
	native, ok := notify.NewNativeToaster(macFiles, nil, func(string) {}, nil)
	if !ok {
		return
	}
	if err := native.ToastNow(t); err != nil {
		log.Printf("notify: notification %q: %v", t.Title, err)
	}
}
