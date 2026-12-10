package files

import (
	"io/fs"
	"os"
	"strings"
)

type FileIDer interface{ FileID() string }

func SameFile(a, b fs.FileInfo) (same, known bool) {
	if os.SameFile(a, a) && os.SameFile(b, b) {
		return os.SameFile(a, b), true
	}
	ia, oka := a.(FileIDer)
	ib, okb := b.(FileIDer)
	if !oka || !okb || !knownID(ia.FileID()) || !knownID(ib.FileID()) {
		return false, false
	}
	return ia.FileID() == ib.FileID(), true
}

func knownID(id string) bool {
	if id == "" {
		return false
	}
	_, ino, ok := strings.Cut(id, ":")
	return !ok || strings.TrimLeft(ino, "0") != ""
}
