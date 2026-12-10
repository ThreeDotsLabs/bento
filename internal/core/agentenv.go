package core

import (
	"path"
	"strings"
)

type AgentEnv struct {
	OS, Arch                 string
	HostOS, HostArch         string
	Places                   []EnvPlace
	Pins                     []EnvPlace
	Network                  NetworkMode
	Except                   []string
	Tools, Packages, Secrets []string
	Sudo, DockerSocket, GPU  bool
}

type EnvAccess string

const (
	EnvWrite  EnvAccess = "write"
	EnvRead   EnvAccess = "read"
	EnvHidden EnvAccess = "hidden"
)

type EnvPlace struct {
	Name   string
	Path   string
	Access EnvAccess
	Row    string
	Note   string
}

func (e AgentEnv) Set() bool { return e.OS != "" }

func (e AgentEnv) EnvPlaceOf(p string) (EnvPlace, bool) {
	p = path.Clean(p)
	var best EnvPlace
	found := false
	for _, pl := range append(append([]EnvPlace(nil), e.Places...), e.Pins...) {
		if pl.Path == "" {
			continue
		}
		root := path.Clean(pl.Path)
		if p != root && !strings.HasPrefix(p, root+"/") {
			continue
		}
		if !found || len(root) > len(path.Clean(best.Path)) {
			best, found = pl, true
		}
	}
	return best, found
}
