package remenvserver

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const maxSeed = 4 << 30

var seedID = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (s *Server) seedDir() string { return filepath.Join(StateDir(s.Home), "seeds") }

func (x gitService) Seed(st remenvv1.Git_SeedServer) error {
	first, err := st.Recv()
	if errors.Is(err, io.EOF) {
		return status.Error(codes.InvalidArgument, "the bundle ended before its last chunk")
	}
	if err != nil {
		return err
	}
	if first.GetPath() != "" {
		return x.seedInto(st, first)
	}
	dir := x.s.seedDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	id := randomHex(16)
	part := filepath.Join(dir, id+".part")
	f, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		_ = f.Close()
		if !keep {
			_ = os.Remove(part)
		}
	}()
	if err := receiveSeed(st, first, f); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(part, filepath.Join(dir, id+".bundle")); err != nil {
		return err
	}
	keep = true
	return st.SendAndClose(&remenvv1.SeedReply{Id: id})
}

func (x gitService) seedInto(st remenvv1.Git_SeedServer, first *remenvv1.SeedChunk) error {
	dst := filepath.Clean(first.GetPath())
	root, rel, err := x.s.inRoot(dst)
	if err != nil {
		return refused(err)
	}
	defer root.Close()
	part := rel + "." + randomHex(8) + ".part"
	f, err := root.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return refused(err)
	}
	keep := false
	defer func() {
		_ = f.Close()
		if !keep {
			_ = root.Remove(part)
		}
	}()
	if err := receiveSeed(st, first, f); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := root.Rename(part, rel); err != nil {
		return refused(err)
	}
	keep = true
	return st.SendAndClose(&remenvv1.SeedReply{})
}

func receiveSeed(st remenvv1.Git_SeedServer, first *remenvv1.SeedChunk, w io.Writer) error {
	h := sha256.New()
	var n int64
	for c := first; ; {
		n += int64(len(c.GetData()))
		if n > maxSeed {
			return status.Errorf(codes.InvalidArgument, "a bundle is at most %d GiB", maxSeed>>30)
		}
		if _, err := w.Write(c.GetData()); err != nil {
			return err
		}
		h.Write(c.GetData())
		if c.GetLast() {
			if hex.EncodeToString(h.Sum(nil)) != c.GetSha256() {
				return status.Error(codes.DataLoss, "what arrived has another SHA-256: nothing was kept")
			}
			return nil
		}
		var err error
		c, err = st.Recv()
		if errors.Is(err, io.EOF) {
			return status.Error(codes.InvalidArgument, "the bundle ended before its last chunk")
		}
		if err != nil {
			return err
		}
	}
}

func (s *Server) seedPath(id string) (string, error) {
	if !seedID.MatchString(id) {
		return "", errors.New("no such bundle from this Mac")
	}
	p := filepath.Join(s.seedDir(), id+".bundle")
	if _, err := os.Stat(p); err != nil {
		return "", errors.New("no such bundle from this Mac")
	}
	return p, nil
}
