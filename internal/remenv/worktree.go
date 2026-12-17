package remenv

import (
	"fmt"
	"io/fs"
	"path"
	"strings"
)

const remEnvPathRoot = "/bento-remote-environments/"

func RemEnvPath(remEnv, remote string) string {
	return remEnvPathRoot + remEnv + "/" + strings.TrimPrefix(remote, "/")
}

func ListedPath(remEnv, listed string) string {
	if _, _, ok := SplitRemEnvPath(listed); ok {
		return listed
	}
	return RemEnvPath(remEnv, listed)
}

func SplitRemEnvPath(p string) (remEnv, remote string, ok bool) {
	rest, found := strings.CutPrefix(p, remEnvPathRoot)
	if !found {
		return "", "", false
	}
	remEnv, remote, found = strings.Cut(rest, "/")
	if !found || remEnv == "" || remote == "" {
		return "", "", false
	}
	return remEnv, "/" + remote, true
}

func IsHostsPath(p string) bool {
	_, _, ok := SplitRemEnvPath(p)
	return ok
}

func RemEnvPrefix(remEnv string) string { return remEnvPathRoot + remEnv }

func RemEnvPathOf(name string) (remEnv, remote string, onRemEnv bool, err error) {
	clean := path.Clean(name)
	if rest, given := strings.CutPrefix(name, remEnvPathRoot); given {
		want, _, _ := strings.Cut(rest, "/")
		remEnv, remote, ok := SplitRemEnvPath(clean)
		if !ok || remEnv != want || want == "" {
			return want, "", true, fmt.Errorf("%s leaves its remote environment's folder: %w", name, fs.ErrPermission)
		}
		return remEnv, remote, true, nil
	}
	remEnv, remote, ok := SplitRemEnvPath(clean)
	return remEnv, remote, ok, nil
}
