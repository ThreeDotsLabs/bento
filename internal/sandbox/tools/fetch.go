package tools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/release"
)

const maxFetched = 1 << 30

func FetchSigned(ctx context.Context, fsys files.FS, client *http.Client, dir, url, sum string, own core.OwnTool, token string) (string, int64, error) {
	path := filepath.Join(dir, sum)
	if st, err := fsys.Stat(path); err == nil && st.Mode().IsRegular() {
		return path, st.Size(), nil
	}
	const what = "its download"
	if err := fsys.MkdirAll(dir, 0o700); err != nil {
		return "", 0, release.NotKept(what, err)
	}
	c := http.Client{Timeout: 10 * time.Minute}
	if client != nil {
		c = *client
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", 0, err
	}
	if token != "" {
		name, scheme := SignInHeader(own)
		v := token
		if scheme != "" {
			v = scheme + " " + token
		}
		req.Header.Set(name, v)
		c.CheckRedirect = release.KeepSignIn([]string{name})
	}
	res, err := c.Do(req)
	if err != nil {
		return "", 0, notFetched{text: "its download didn't come (" + strings.TrimSuffix(said.Of(err), ".") + ")", err: err}
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("its download answered %s", res.Status)
	}
	tmp, err := fsys.CreateTemp(dir, ".part-")
	if err != nil {
		return "", 0, release.NotKept(what, err)
	}
	defer fsys.Remove(tmp.Name())
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(res.Body, maxFetched+1))
	var file *fs.PathError
	switch cerr := tmp.Close(); {
	case errors.As(err, &file):
		return "", 0, release.NotKept(what, err)
	case err != nil:
		return "", 0, notFetched{text: "its download broke off (" + strings.TrimSuffix(said.Of(err), ".") + ")", err: err}
	case cerr != nil:
		return "", 0, release.NotKept(what, cerr)
	}
	if n > maxFetched || hex.EncodeToString(h.Sum(nil)) != sum {
		return "", 0, errors.New("its download doesn't have the lock's SHA-256: nothing sent")
	}
	return path, n, release.NotKept(what, fsys.Rename(tmp.Name(), path))
}

type notFetched struct {
	text string
	err  error
}

func (e notFetched) Error() string { return e.text }

func (e notFetched) Unwrap() error { return e.err }
