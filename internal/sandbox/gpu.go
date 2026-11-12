package sandbox

import (
	"strings"
	"time"
)

const (
	GPUDockerOnMac = "Docker on a Mac can't reach the GPU. Run in the Mac sandbox for Metal."
	GPUVMOnMac     = "A Private VM on a Mac can't reach the GPU. Run in the Mac sandbox for Metal."
)

type GPU struct {
	NVIDIA  bool        `json:"nvidia,omitempty"`
	Devices []GPUDevice `json:"devices,omitempty"`
}

type GPUDevice struct {
	Path string `json:"path"`
	GID  uint32 `json:"gid"`
}

func (g GPU) Available() bool { return g.NVIDIA || len(g.Devices) > 0 }

func (g GPU) String() string {
	var parts []string
	if g.NVIDIA {
		parts = append(parts, "all NVIDIA GPUs")
	}
	for _, d := range g.Devices {
		parts = append(parts, d.Path)
	}
	return strings.Join(parts, ", ")
}

type GPUReport struct {
	Unreachable string
	At          time.Time
	Found       GPU
	Why         string
}
