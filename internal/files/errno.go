package files

import (
	"errors"
	"io/fs"
	"strings"
	"syscall"
)

func Says(err error, errno syscall.Errno) bool {
	if errors.Is(err, errno) {
		return true
	}
	return err != nil && errors.Is(err, fs.ErrPermission) && strings.Contains(err.Error(), errno.Error())
}
