package app

import (
	"bytes"
	"context"
	"errors"
	"io"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
)

func (a *App) checkCopy(ctx context.Context, api remenv.API, rev uint64, there, here string) (core.ConvCopyCheck, error) {
	fi, err := api.StatFile(ctx, there, true)
	if err != nil {
		return core.ConvCopyCheck{}, err
	}
	st, err := a.Files.Lstat(here)
	if err != nil {
		return core.ConvCopyCheck{}, err
	}
	out := core.ConvCopyCheck{Written: fi.ModTime}
	ours, theirs := st.Size(), fi.Size
	n := min(ours, theirs)
	from := max(n-copyTail, 0)
	mine, err := a.readHere(here, from, n-from)
	if err != nil {
		return core.ConvCopyCheck{}, err
	}
	got, err := readThere(ctx, api, rev, there, from, n-from)
	if err != nil {
		return core.ConvCopyCheck{}, err
	}
	switch prefix := bytes.Equal(mine, got); {
	case !prefix:
		out.Rewritten = true
	case ours == theirs:
		out.Same = true
	case ours > theirs:
		out.HereNewer, out.HereMore = true, ours-theirs
	default:
		out.ThereMore = theirs - ours
	}
	if out.Differs() && theirs > maxCopiedFile {
		out.CantBring = whyTooBig()
	}
	return out, nil
}

func (a *App) readHere(p string, offset, n int64) ([]byte, error) {
	f, err := a.Files.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, n)
	got, err := f.ReadAt(buf, offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return buf[:got], nil
}

func readThere(ctx context.Context, api remenv.API, rev uint64, p string, offset, n int64) ([]byte, error) {
	if n <= 0 {
		return nil, nil
	}
	var data []byte
	var err error
	if rev >= remenvapi.ReadPieceSince {
		data, _, err = api.ReadFilePiece(ctx, p, offset, n)
	} else {
		data, _, err = api.ReadFileAt(ctx, p, offset)
	}
	if err != nil {
		return nil, err
	}
	return data[:min(int64(len(data)), n)], nil
}
