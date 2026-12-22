package remenvapi

import (
	"context"
	"io"
	"sync"
)

func Opening(ctx context.Context, c io.Closer) (opened func() error) {
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	var once sync.Once
	var err error
	return func() error {
		once.Do(func() {
			if !stop() {
				err = ctx.Err()
			}
		})
		return err
	}
}
