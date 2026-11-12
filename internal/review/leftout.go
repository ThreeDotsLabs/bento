package review

import (
	"path"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type LeftOutReason string

const (
	LeftByYou   LeftOutReason = "left out by you"
	LeftSecret  LeftOutReason = "may hold a secret"
	LeftJunk    LeftOutReason = "left by a tool"
	LeftProgram LeftOutReason = "a built program"
	LeftLarge   LeftOutReason = "large"
)

const LargeNewFile = 10 << 20

func LeftOut(c core.Changes, f gitdiff.File) LeftOutReason {
	if f.Kind != gitdiff.Untracked {
		return ""
	}
	held := HoldBack(f.Path, f.Size, f.Binary, f.NewMode)
	if !c.Shelved(f.Path, held != "") {
		return ""
	}
	if held == "" || c.LeftByYou(f.Path) {
		return LeftByYou
	}
	return held
}

func Ticked(c core.Changes, f gitdiff.File) bool {
	return c.Ticked(f.Path, LeftOut(c, f) != "")
}

func HoldBack(p string, size int64, binary bool, mode string) LeftOutReason {
	name := strings.ToLower(path.Base(p))
	switch {
	case secretName(name):
		return LeftSecret
	case junkName(name):
		return LeftJunk
	case binary && mode == gitdiff.ModeExecutable:
		return LeftProgram
	case size >= LargeNewFile:
		return LeftLarge
	}
	return ""
}

func secretName(name string) bool {
	if name == ".env" || strings.HasPrefix(name, ".env.") {
		switch strings.TrimPrefix(name, ".env.") {
		case "example", "sample", "template", "dist", "defaults":
			return false
		}
		return true
	}
	switch name {
	case "id_rsa", "id_dsa", "id_ecdsa", "id_ed25519", ".netrc", ".pgpass", ".htpasswd":
		return true
	}
	switch path.Ext(name) {
	case ".pem", ".key", ".p12", ".pfx", ".jks", ".keystore", ".kdbx":
		return true
	}
	return false
}

func junkName(name string) bool {
	switch name {
	case ".ds_store", "thumbs.db", "desktop.ini":
		return true
	}
	if strings.HasSuffix(name, "~") || strings.HasPrefix(name, ".#") || (strings.HasPrefix(name, "#") && strings.HasSuffix(name, "#")) {
		return true
	}
	switch path.Ext(name) {
	case ".orig", ".rej", ".swp", ".swo", ".bak", ".tmp", ".log":
		return true
	}
	return false
}
