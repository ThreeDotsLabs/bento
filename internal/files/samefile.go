package files

import (
	"io/fs"
	"os"
	"strconv"
	"strings"
	"syscall"
)

type FileIDer interface{ FileID() string }

func SameFile(a, b fs.FileInfo) (same, known bool) {
	if os.SameFile(a, a) && os.SameFile(b, b) {
		return os.SameFile(a, b), true
	}
	ia, ib := IDOf(a), IDOf(b)
	if ia == "" || ib == "" {
		return false, false
	}
	return ia == ib, true
}

func knownID(id string) bool {
	if id == "" {
		return false
	}
	_, ino, ok := strings.Cut(id, ":")
	return !ok || strings.TrimLeft(ino, "0") != ""
}

func IDOf(fi fs.FileInfo) string {
	if fi == nil {
		return ""
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return strconv.FormatUint(uint64(st.Dev), 10) + ":" + strconv.FormatUint(uint64(st.Ino), 10)
	}
	if i, ok := fi.(FileIDer); ok && knownID(i.FileID()) {
		return i.FileID()
	}
	return ""
}
