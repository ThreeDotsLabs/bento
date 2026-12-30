package review

import (
	"path"
	"strconv"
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
	return leftOut(c, countedFile(f))
}

func leftOut(c core.Changes, f core.DirtyFile) LeftOutReason {
	if !f.New || !c.Shelved(f.Path, f.Held != "") {
		return ""
	}
	if f.Held == "" || c.LeftByYou(f.Path) {
		return LeftByYou
	}
	return LeftOutReason(f.Held)
}

func countedFile(f gitdiff.File) core.DirtyFile {
	d := core.DirtyFile{Path: f.Path, New: f.Kind == gitdiff.Untracked}
	if d.New {
		d.Held = string(HoldBack(f.Path, f.Size, f.Binary, f.NewMode))
	}
	return d
}

func Counted(files []gitdiff.File) (list []core.DirtyFile, held int) {
	list = make([]core.DirtyFile, len(files))
	for i, f := range files {
		if list[i] = countedFile(f); list[i].Held != "" {
			held++
		}
	}
	return list, held
}

type Out struct {
	Path  string
	ByYou bool
}

func NotTaken(c core.Changes, d core.Dirty) (out []Out) {
	if d.Held == 0 && c.Pinned == nil && len(c.Unticked) == 0 && len(c.LeftOut) == 0 {
		return nil
	}
	for _, f := range d.List {
		if why := leftOut(c, f); !c.Ticked(f.Path, why != "") {
			out = append(out, Out{Path: f.Path, ByYou: why == "" || why == LeftByYou})
		}
	}
	return out
}

func OnlyLeftOut(out []Out, place string) string {
	what := path.Base(out[0].Path) + " is"
	if len(out) > 1 {
		what = strconv.Itoa(len(out)) + " files are"
	}
	return "only " + what + " left" + core.Placed(" in ", place) + ", and " + WhoLeavesOut(out)
}

func WhoLeavesOut(out []Out) string {
	them := "it"
	if len(out) > 1 {
		them = "them"
	}
	yours := 0
	for _, f := range out {
		if f.ByYou {
			yours++
		}
	}
	switch yours {
	case 0:
		return "bento leaves " + them + " out"
	case len(out):
		return "you left " + them + " out"
	}
	return "all are left out"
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
