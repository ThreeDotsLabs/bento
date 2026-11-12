//go:build unix

package gitcmd

import (
	"os"
	"syscall"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

func ownFolder(fsys files.FS, path string) bool {
	st, err := fsys.Lstat(path)
	if err != nil || !st.IsDir() || st.Mode().Perm()&0o077 != 0 {
		return false
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	return ok && int(sys.Uid) == os.Getuid()
}
