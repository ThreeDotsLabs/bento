package vm

import (
	"fmt"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

const Prefix = "bento-"

func Name(installID, spaceID string) string { return Prefix + installID + "-" + spaceID }

func Owned(name string) bool { return strings.HasPrefix(name, Prefix) }

type Mount struct {
	Path     string `json:"path"`
	Writable bool   `json:"writable"`
}

type Spec struct {
	Name      string  `json:"name"`
	CPUs      int     `json:"cpus"`
	MemoryGiB int     `json:"memoryGiB"`
	DiskGiB   int     `json:"diskGiB"`
	Mounts    []Mount `json:"mounts"`
}

const (
	DefaultCPUs      = 6
	DefaultMemoryGiB = 8
	DefaultDiskGiB   = 60
)

func (s Spec) withDefaults() Spec {
	if s.CPUs <= 0 {
		s.CPUs = DefaultCPUs
	}
	if s.MemoryGiB <= 0 {
		s.MemoryGiB = DefaultMemoryGiB
	}
	if s.DiskGiB <= 0 {
		s.DiskGiB = DefaultDiskGiB
	}
	return s
}

func checkMount(p string) error {
	switch {
	case !filepath.IsAbs(p):
		return fmt.Errorf("%q isn't an absolute path", p)
	case filepath.Clean(p) != p:
		return fmt.Errorf("%q isn't a clean path", p)
	case p == "/" || p == "/Users" || filepath.Dir(p) == "/Users" || p == "/private" || p == "/var":
		return fmt.Errorf("%q is too wide to give a VM", p)
	}
	return nil
}

func Template(s Spec) ([]byte, error) {
	s = s.withDefaults()
	mounts := []map[string]any{}
	for _, m := range s.Mounts {
		if err := checkMount(m.Path); err != nil {
			return nil, err
		}
		mounts = append(mounts, map[string]any{"location": m.Path, "mountPoint": m.Path, "writable": m.Writable})
	}
	doc := map[string]any{
		"minimumLimaVersion": "2.0.0",
		"base":               []string{"template:_images/ubuntu-lts"},
		"vmType":             "vz",
		"mountType":          "virtiofs",
		"vmOpts":             map[string]any{"vz": map[string]any{"rosetta": map[string]any{"enabled": true, "binfmt": true}}},
		"cpus":               s.CPUs,
		"memory":             fmt.Sprintf("%dGiB", s.MemoryGiB),
		"disk":               fmt.Sprintf("%dGiB", s.DiskGiB),
		"mounts":             mounts,
		"containerd":         map[string]any{"system": false, "user": false},
		"provision": []map[string]any{
			{"mode": "system", "script": "#!/bin/sh\nsed -i 's/host.lima.internal.*/host.lima.internal host.docker.internal/' /etc/hosts\n"},
			{"mode": "system", "script": "#!/bin/bash\nset -eux -o pipefail\ncommand -v docker >/dev/null 2>&1 && exit 0\nexport DEBIAN_FRONTEND=noninteractive\ncurl -fsSL https://get.docker.com | sh\n"},
			{"mode": "yq", "path": "/etc/systemd/system/docker.socket.d/override.conf", "format": "ini", "expression": `.Socket.SocketUser="{{.User}}"`},
		},
		"probes": []map[string]any{{
			"script": "#!/bin/bash\nset -eux -o pipefail\ntimeout 300s bash -c 'until command -v docker >/dev/null 2>&1; do sleep 3; done'\ntimeout 120s bash -c 'until pgrep dockerd; do sleep 3; done'\n",
			"hint":   "See /var/log/cloud-init-output.log in the VM",
		}},
		"hostResolver": map[string]any{"hosts": map[string]any{"host.docker.internal": "host.lima.internal"}},
		"portForwards": []map[string]any{{"guestSocket": "/var/run/docker.sock", "hostSocket": "{{.Dir}}/sock/docker.sock"}},
	}
	return yaml.Marshal(doc)
}

func Cover(have, need []Mount) []Mount {
	out := append([]Mount(nil), have...)
	for _, n := range need {
		seen := false
		for _, m := range out {
			if (n.Path == m.Path || strings.HasPrefix(n.Path, m.Path+"/")) && (m.Writable || !n.Writable) {
				seen = true
				break
			}
		}
		if !seen {
			out = append(out, n)
		}
	}
	return out
}
