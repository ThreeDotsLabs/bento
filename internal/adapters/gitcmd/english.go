package gitcmd

import (
	"os"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

func environ(base []string, hooks bool, more ...string) []string {
	more = append([]string{NoLazyFetch}, more...)
	if hooks {
		return append(EnglishGit(base), more...)
	}
	return append(English(base), more...)
}

const NoLazyFetch = "GIT_NO_LAZY_FETCH=1"

func English(env []string) []string {
	all := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "LC_ALL="); ok {
			all = v
		}
	}
	out := make([]string, 0, len(env)+2)
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		switch {
		case name == "LC_ALL", name == "LC_MESSAGES", name == "LANGUAGE":
			continue
		case all != "" && (name == "LANG" || strings.HasPrefix(name, "LC_")):
			continue
		}
		out = append(out, kv)
	}
	if all != "" {
		out = append(out, "LANG="+all)
	}
	return append(out, "LC_MESSAGES=C")
}

func EnglishGit(env []string) []string {
	out := slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		return strings.HasPrefix(kv, "GIT_TEXTDOMAINDIR=")
	})
	return append(out, "GIT_TEXTDOMAINDIR="+os.DevNull)
}

func SpawnUser(fsys files.FS, dir string, args ...string) spawn.Cmd {
	return Route(fsys, spawn.Cmd{
		Path:     "git",
		Args:     args,
		Dir:      dir,
		Env:      environ(fsys.Environ(), false, append(UserEnv(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")...),
		PipeWait: PipeWait,
	})
}
