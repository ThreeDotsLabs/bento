//go:build !linux

package remenvserver

import (
	"errors"
	"os"
)

func execHandOver(*os.File, string, *handing) error {
	return errors.New("a hand-over needs Linux")
}
