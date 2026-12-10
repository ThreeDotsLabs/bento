package agent

import (
	"context"
	"errors"
	"time"

	"golang.org/x/net/websocket"
)

func KeepCodexControl(ctx context.Context, hookURL string, backend CodexController) error {
	for {
		err := RunCodexControl(ctx, hookURL, backend)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if codexControlRefused(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(codexReconnectWait):
		}
	}
}

var codexReconnectWait = time.Second

func codexControlRefused(err error) bool {
	var dial *websocket.DialError
	return errors.As(err, &dial) && dial.Err == websocket.ErrBadStatus
}
