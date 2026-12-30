package gitdiff

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Held struct {
	fsys files.FS
	dir  string
	root files.Root
}

func Hold(fsys files.FS, dir string) (*Held, error) {
	r, err := fencedRoot(fsys, dir)
	if err != nil {
		return nil, err
	}
	return &Held{fsys: fsys, dir: dir, root: r}, nil
}

func (h *Held) Close() error { return h.root.Close() }

func (h *Held) open(rel string) (files.File, error) {
	f, err := h.root.Open(rel)
	if err == nil {
		return f, nil
	}
	if link, lerr := behindLink(h.fsys, h.dir, rel); lerr == nil && link != "" {
		return nil, BehindLinkError{Path: link}
	}
	return nil, wholePath(h.dir, err)
}

func wholePath(dir string, err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) && !filepath.IsAbs(pe.Path) {
		pe.Path = filepath.Join(dir, pe.Path)
	}
	return err
}

func (h *Held) fingerprint(rel string) (string, error) {
	f, err := h.root.Open(rel)
	if err != nil {
		return fingerprint(h.fsys, h.dir, rel)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return fingerprint(h.fsys, h.dir, rel)
	}
	return sumOf(f, info)
}

func (h *Held) WrittenAs(rel string) (Wrote, error) {
	sum, err := h.fingerprint(rel)
	if err != nil {
		return Wrote{}, err
	}
	return Wrote{Path: rel, Sum: sum, Written: sum != "gone"}, nil
}

func sumOf(f io.Reader, info fs.FileInfo) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	exec := "-"
	if info.Mode()&0o111 != 0 {
		exec = "x"
	}
	return exec + hex.EncodeToString(h.Sum(nil)), nil
}

func eachAtOnce(ctx context.Context, n int, do func(i int) error) error {
	errs := make([]error, n)
	var failed atomic.Bool
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(fingerprintsAtOnce, n) {
		wg.Add(1)
		crash.Go("gitdiff: reading files", func() {
			defer wg.Done()
			for i := int(next.Add(1)) - 1; i < n && !failed.Load() && ctx.Err() == nil; i = int(next.Add(1)) - 1 {
				if errs[i] = do(i); errs[i] != nil {
					failed.Store(true)
				}
			}
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return ctx.Err()
}

const aheadPieces = 64

type ahead struct {
	file files.File
	err  error
}

func openAhead(ctx context.Context, sizes []int64, open func(i int) (files.File, error)) (next func() ahead, written func(), stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	room := make(chan struct{}, aheadPieces)
	queue := make(chan chan ahead, fingerprintsAtOnce-1)
	var held []int
	var mu sync.Mutex
	crash.Go("gitdiff: opening files ahead", func() {
		defer close(queue)
		for i, size := range sizes {
			if size < 0 {
				continue
			}
			pieces := int(min(size/copyPiece+1, aheadPieces))
			for range pieces {
				select {
				case room <- struct{}{}:
				case <-ctx.Done():
					return
				}
			}
			mu.Lock()
			held = append(held, pieces)
			mu.Unlock()
			got := make(chan ahead, 1)
			crash.Go("gitdiff: reading files", func() {
				f, err := open(i)
				got <- ahead{f, err}
			})
			select {
			case queue <- got:
			case <-ctx.Done():
				closeAhead(got)
				return
			}
		}
	})
	next = func() ahead {
		got, ok := <-queue
		if !ok {
			return ahead{err: context.Cause(ctx)}
		}
		return <-got
	}
	written = func() {
		mu.Lock()
		if len(held) == 0 {
			mu.Unlock()
			return
		}
		pieces := held[0]
		held = held[1:]
		mu.Unlock()
		for range pieces {
			<-room
		}
	}
	stop = func() {
		cancel()
		for got := range queue {
			closeAhead(got)
		}
	}
	return next, written, stop
}

func closeAhead(got chan ahead) {
	if o := <-got; o.file != nil {
		_ = o.file.Close()
	}
}
