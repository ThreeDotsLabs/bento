package gpuprobe

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"syscall"

	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

const DeviceRoot = "/bento-host-dev"

const (
	NoneFound       = "the engine's host has no NVIDIA GPU and nothing in /dev/dri"
	NoNVIDIAToolkit = "an NVIDIA GPU is there, but not the NVIDIA Container Toolkit: install it on the engine's host"
)

type Runner interface {
	RunOnce(context.Context, sandbox.OneShot) (int, string, error)
}

type Probe struct {
	Image     string
	HelperDir string
	Labels    map[string]string
	Toolkit   bool
}

func Detect(ctx context.Context, eng Runner, p Probe) (gpu sandbox.GPU, why string, err error) {
	code, out, err := eng.RunOnce(ctx, sandbox.OneShot{
		Image: p.Image, User: "0", Network: "none", Labels: p.Labels,
		Entrypoint: []string{sandbox.Helper}, Cmd: []string{"gpu"},
		Mounts: []sandbox.Mount{
			{Kind: sandbox.Bind, Source: p.HelperDir, Target: sandbox.HelperDir, ReadOnly: true},
			{Kind: sandbox.Bind, Source: "/dev", Target: DeviceRoot, ReadOnly: true},
		},
	})
	if err != nil {
		return gpu, "", fmt.Errorf("reading the engine's GPU devices: %w", err)
	}
	if code != 0 {
		return gpu, "", fmt.Errorf("reading the engine's GPU devices (exit %d): %s", code, out)
	}
	if err := json.Unmarshal([]byte(out), &gpu); err != nil {
		return sandbox.GPU{}, "", fmt.Errorf("reading the GPU helper's answer: %w", err)
	}
	for _, d := range gpu.Devices {
		if !renderPath.MatchString(d.Path) && d.Path != "/dev/kfd" {
			return sandbox.GPU{}, "", fmt.Errorf("the GPU helper named %q, not a GPU device", d.Path)
		}
	}
	nvidia := gpu.NVIDIA
	gpu.NVIDIA = nvidia && p.Toolkit
	switch {
	case gpu.Available():
		return gpu, "", nil
	case nvidia:
		return gpu, NoNVIDIAToolkit, nil
	}
	return gpu, NoneFound, nil
}

var (
	renderPath = regexp.MustCompile(`^/dev/dri/renderD[0-9]+$`)
	nvidiaName = regexp.MustCompile(`^nvidia[0-9]+$`)
)

func Inspect(root string) (sandbox.GPU, error) {
	var gpu sandbox.GPU
	entries, err := os.ReadDir(root)
	if err != nil {
		return gpu, err
	}
	for _, e := range entries {
		if nvidiaName.MatchString(e.Name()) && character(filepath.Join(root, e.Name())) && character(filepath.Join(root, "nvidiactl")) {
			gpu.NVIDIA = true
		}
	}
	nodes, err := filepath.Glob(filepath.Join(root, "dri", "renderD*"))
	if err != nil {
		return gpu, err
	}
	for _, node := range nodes {
		path := "/dev/dri/" + filepath.Base(node)
		if !renderPath.MatchString(path) || !character(node) {
			continue
		}
		d, err := describe(node, path)
		if err != nil {
			return gpu, err
		}
		gpu.Devices = append(gpu.Devices, d)
	}
	if len(gpu.Devices) > 0 && character(filepath.Join(root, "kfd")) {
		d, err := describe(filepath.Join(root, "kfd"), "/dev/kfd")
		if err != nil {
			return gpu, err
		}
		gpu.Devices = append(gpu.Devices, d)
	}
	return gpu, nil
}

func character(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func describe(source, path string) (sandbox.GPUDevice, error) {
	st, err := os.Stat(source)
	if err != nil {
		return sandbox.GPUDevice{}, err
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return sandbox.GPUDevice{}, fmt.Errorf("can't read the group of %s", path)
	}
	return sandbox.GPUDevice{Path: path, GID: sys.Gid}, nil
}
