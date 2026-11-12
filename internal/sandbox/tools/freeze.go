package tools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Downloader interface {
	Open(ctx context.Context, url string) (io.ReadCloser, error)
}

type Sizes map[Platform]int64

func Freeze(ctx context.Context, dl Downloader, name, version string, urls map[Platform]string, own core.OwnTool) (core.FrozenTool, Sizes, error) {
	ft := core.FrozenTool{For: version, Version: version, Backend: "http:" + name, Files: map[string]core.FrozenFile{}, Own: &own}
	sizes := Sizes{}
	for _, p := range Platforms {
		u, ok := urls[p]
		if !ok {
			continue
		}
		sum, n, err := hashOf(ctx, dl, u)
		if err != nil {
			return core.FrozenTool{}, nil, fmt.Errorf("%s's %s file: %w", name, p, err)
		}
		ft.Files[string(p)] = core.FrozenFile{URL: u, Checksum: "sha256:" + sum}
		sizes[p] = n
	}
	if len(ft.Files) == 0 {
		return core.FrozenTool{}, nil, fmt.Errorf("%s has no file to freeze", name)
	}
	return ft, sizes, nil
}

func hashOf(ctx context.Context, dl Downloader, url string) (string, int64, error) {
	r, err := dl.Open(ctx, url)
	if err != nil {
		return "", 0, err
	}
	defer r.Close()
	h := sha256.New()
	n, err := io.Copy(h, r)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}
