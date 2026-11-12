//go:build !linux && !(darwin && cgo)

package term

import "errors"

func processDir(int) (string, error) {
	return "", errors.New("reading a process's working directory is not supported on this platform")
}
