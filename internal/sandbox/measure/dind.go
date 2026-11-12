package measure

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/docker"
)

const (
	GoImage       = "golang:1.26"
	IntelPlatform = "linux/amd64"
	NativeImage   = "bento-measure/go:native"
	IntelImage    = "bento-measure/go:intel"
)

var dindEnv = []string{"GOFLAGS=-mod=vendor", "GOPROXY=off", "GOTOOLCHAIN=local", "GOWORK=off", "CGO_ENABLED=0"}

func dial(a Args) (*docker.Client, error) {
	if a.DockerHost == "" {
		return nil, skipped("no Docker here")
	}
	return docker.Dial(a.DockerHost)
}

func dindRun(ctx context.Context, a Args) (time.Duration, error) {
	eng, err := dial(a)
	if err != nil {
		return 0, err
	}
	defer eng.Close()
	src := []sandbox.Mount{{Kind: sandbox.Bind, Source: a.DinD, Target: "/w", ReadOnly: true}}
	build := sandbox.OneShot{Image: NativeImage, Cmd: []string{"sh", "-c", "cd /w && go build ./..."}, Mounts: src}
	intel := sandbox.OneShot{Image: IntelImage, Platform: IntelPlatform, Cmd: []string{"go", "env", "GOARCH"}}
	start := time.Now()
	for _, r := range []sandbox.OneShot{build, intel} {
		r.Env, r.Labels, r.Network = dindEnv, a.Labels, "none"
		code, out, err := eng.RunOnce(ctx, r)
		if err != nil {
			return 0, err
		}
		if code != 0 {
			return 0, fmt.Errorf("%s exited %d: %s", r.Cmd[len(r.Cmd)-1], code, lastLine(out))
		}
		if r.Platform == IntelPlatform && strings.TrimSpace(lastLine(out)) != "amd64" {
			return 0, fmt.Errorf("the Intel image ran as %q", lastLine(out))
		}
	}
	return time.Since(start), nil
}

func dindBuild(ctx context.Context, a Args) (time.Duration, error) {
	eng, err := dial(a)
	if err != nil {
		return 0, err
	}
	defer eng.Close()
	const dockerfile = "Dockerfile.bento-measure"
	body, err := tarWith(a.DinD, dockerfile, "FROM "+NativeImage+"\nWORKDIR /w\nCOPY . .\n"+
		"ENV GOFLAGS=-mod=vendor GOPROXY=off GOTOOLCHAIN=local GOWORK=off CGO_ENABLED=0\nRUN go build ./...\n")
	if err != nil {
		return 0, err
	}
	tag := "bento-measure-build:" + strconv.Itoa(a.Round) + "-" + randomSuffix()
	start := time.Now()
	err = eng.Build(ctx, sandbox.BuildRequest{Tag: tag, Context: bytes.NewReader(body), Dockerfile: dockerfile, Labels: a.Labels, NoCache: true}, nil)
	d := time.Since(start)
	_ = eng.RemoveImage(context.WithoutCancel(ctx), tag)
	return d, err
}

func tarWith(dir, name, content string) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	err := filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || !info.Mode().IsRegular() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := tw.WriteHeader(&tar.Header{Name: filepath.ToSlash(rel), Mode: int64(info.Mode().Perm()), Size: int64(len(b)), ModTime: info.ModTime()}); err != nil {
			return err
		}
		_, err = tw.Write(b)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(content)), ModTime: time.Now()}); err != nil {
		return nil, err
	}
	if _, err := tw.Write([]byte(content)); err != nil {
		return nil, err
	}
	return buf.Bytes(), tw.Close()
}
