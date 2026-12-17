//go:build darwin && !cgo

package procargs

import "errors"

func Dir(int) (string, error) {
	return "", errors.ErrUnsupported
}
