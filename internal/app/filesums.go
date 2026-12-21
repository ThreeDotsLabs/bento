package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"sync"
)

type fileSums struct {
	sha      perFile
	versions perFile
}

type perFile struct {
	mu     sync.Mutex
	got    map[fileSumKey]string
	flight flight
}

type fileSumKey struct {
	path      string
	size, mod int64
}

func (p *perFile) learn(ctx context.Context, key fileSumKey, fn func(context.Context) (string, error)) (string, error) {
	if v, ok := p.kept(key); ok {
		return v, nil
	}
	return onceCtx(ctx, &p.flight, fmt.Sprintf("%s|%d|%d", key.path, key.size, key.mod), func(ctx context.Context) (string, error) {
		if v, ok := p.kept(key); ok {
			return v, nil
		}
		v, err := fn(ctx)
		if err != nil || v == "" {
			return v, err
		}
		p.mu.Lock()
		if p.got == nil {
			p.got = map[fileSumKey]string{}
		}
		p.got[key] = v
		p.mu.Unlock()
		return v, nil
	})
}

func (p *perFile) kept(key fileSumKey) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	v, ok := p.got[key]
	return v, ok
}

func (a *App) fileSHA256(path string) (string, error) {
	st, err := a.Files.Stat(path)
	if err != nil {
		return "", err
	}
	key := fileSumKey{path: path, size: st.Size(), mod: st.ModTime().UnixNano()}
	return a.sums.sha.learn(context.Background(), key, func(context.Context) (string, error) {
		f, err := a.Files.Open(path)
		if err != nil {
			return "", err
		}
		defer f.Close()
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return "", err
		}
		return hex.EncodeToString(h.Sum(nil)), nil
	})
}

func (a *App) macVersion(ctx context.Context, bin string, ask func(context.Context) (string, error)) (string, error) {
	st, err := a.Files.Stat(bin)
	if err != nil {
		return ask(ctx)
	}
	return a.sums.versions.learn(ctx, fileSumKey{path: bin, size: st.Size(), mod: st.ModTime().UnixNano()}, ask)
}
