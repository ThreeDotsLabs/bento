//go:build !darwin

package sound

import "github.com/ThreeDotsLabs/bento/internal/files"

type Native struct{ Silent }

func NewNative(files.FS, func(format string, args ...any)) *Native { return &Native{} }
