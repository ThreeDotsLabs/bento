//go:build darwin && !cgo

package procargs

import "errors"

func Name(int) (string, error) {
	return "", errors.ErrUnsupported
}
