//go:build !linux && !(darwin && cgo)

package attempt

import "errors"

func readClipboard() error {
	return errors.New("not tried on this system")
}
