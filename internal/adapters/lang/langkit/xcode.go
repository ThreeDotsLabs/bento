package langkit

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

type Xcode struct {
	Select string
	Xcrun  string
}

func (x Xcode) Find(ctx context.Context, env server.Env, tool string) string {
	sel, xcrun := x.Select, x.Xcrun
	if sel == "" {
		sel = "/usr/bin/xcode-select"
	}
	if xcrun == "" {
		xcrun = "/usr/bin/xcrun"
	}
	if !IsExecutable(env, sel) || !IsExecutable(env, xcrun) {
		return ""
	}
	dev, err := Output(ctx, env, sel, "-p")
	dev = strings.TrimSpace(dev)
	if err != nil || dev == "" || !Exists(env, dev) {
		return ""
	}
	out, err := Output(ctx, env, xcrun, "--find", tool)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func OffShims(cands []Candidate) []Candidate {
	if runtime.GOOS != "darwin" {
		return cands
	}
	var out []Candidate
	for _, c := range cands {
		if filepath.Dir(c.Path) != "/usr/bin" {
			out = append(out, c)
		}
	}
	return out
}

func XcodeWhere(path string) string {
	if strings.Contains(path, "/CommandLineTools/") {
		return "the Command Line Tools'"
	}
	return "Xcode's"
}
