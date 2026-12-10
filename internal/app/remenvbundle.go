package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
)

type bringSeen struct {
	packing    bool
	done, size int64
	down, next time.Time
}

func (b bringSeen) count(now time.Time, machine string) string {
	out := remenv.MB(b.done) + " so far"
	if b.size > 0 {
		out = remenv.MBOf(b.done, b.size)
	}
	if !b.down.IsZero() {
		out += " · " + core.CantReachWords(machine, b.down, b.next, now) + ", from where it stopped"
	}
	return out
}

func (b bringSeen) percent() int {
	if b.packing || b.size <= 0 {
		return 0
	}
	return max(int(b.done*100/b.size), 1)
}

const bringPiece = 1 << 20

const bringDownFor = 5 * time.Minute

func (a *App) bundleFrom(ctx context.Context, remEnvDir string, w io.Writer, seen func(bringSeen), revs ...string) error {
	if p, ok := a.packedBringAt(remEnvDir); ok {
		return p.bring(ctx, w, seen, revs...)
	}
	cw := &countWriter{w: w, on: func(n int64) { seen(bringSeen{done: n}) }}
	err := a.realAt(remEnvDir).Bundle(ctx, cw, revs...)
	seen(bringSeen{done: cw.n})
	return err
}

func (a *App) packedBringAt(remEnvDir string) (packedBring, bool) {
	id, _, ok := remenv.SplitRemEnvPath(remEnvDir)
	if !ok || a.remEnvFiles == nil {
		return packedBring{}, false
	}
	if h, known := a.remEnvFiles.dir.get(core.ID(id)); !known || h.Revision < remenvapi.ReadPieceSince {
		return packedBring{}, false
	}
	r, err := a.gitRepo(remEnvDir)
	if err != nil {
		return packedBring{}, false
	}
	_, _, common, ok := git.FoldersOf(r)
	if !ok || common == "" {
		return packedBring{}, false
	}
	files := a.remEnvFiles
	return packedBring{
		file: filepath.Join(common, "bento-bring-"+newStartID()+".bundle"),
		pack: realOf(r).BundleFile,
		size: func(file string) (int64, error) {
			fi, err := files.Stat(file)
			if err != nil {
				return 0, err
			}
			return fi.Size(), nil
		},
		read: func(ctx context.Context, file string, offset int64) ([]byte, int64, error) {
			api, remote, _, err := files.on(file)
			if err != nil {
				return nil, 0, err
			}
			return api.ReadFilePiece(ctx, remote, offset, bringPiece)
		},
		remove: files.Remove,
		now:    a.now,
	}, true
}

type packedBring struct {
	file   string
	pack   func(ctx context.Context, file string, revs ...string) error
	size   func(file string) (int64, error)
	read   func(ctx context.Context, file string, offset int64) ([]byte, int64, error)
	remove func(file string) error
	now    func() time.Time
}

func (p packedBring) bring(ctx context.Context, w io.Writer, seen func(bringSeen), revs ...string) error {
	defer func() { _ = p.remove(p.file) }()
	seen(bringSeen{packing: true})
	if err := p.pack(ctx, p.file, revs...); err != nil {
		return err
	}
	size, err := p.size(p.file)
	if err != nil {
		return err
	}
	seen(bringSeen{size: size})
	return p.send(ctx, w, size, seen)
}

func (p packedBring) send(ctx context.Context, w io.Writer, size int64, seen func(bringSeen)) error {
	var done int64
	var down time.Time
	wait := startWaitFirst
	for done < size {
		data, _, err := p.read(ctx, p.file, done)
		if err == nil && len(data) == 0 {
			err = fmt.Errorf("%s ended at %d of its %d bytes", filepath.Base(p.file), done, size)
		}
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
				return err
			}
			now := p.now()
			if down.IsZero() {
				down = now
			}
			if now.Sub(down) >= bringDownFor {
				return err
			}
			seen(bringSeen{done: done, size: size, down: down, next: now.Add(wait)})
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(wait):
			}
			wait = min(wait*2, startWaitMost)
			continue
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
		done += int64(len(data))
		down, wait = time.Time{}, startWaitFirst
		seen(bringSeen{done: done, size: size})
	}
	return nil
}
