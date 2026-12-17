package app

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
)

const credentialsMax = 4 << 20

func (a *App) MCPOldSignIns() ([]mcp.OldSignIn, bool) {
	v := &a.mcpv
	return v.old, v.oldRead
}

func (a *App) RefreshMCPOldSignIns() {
	dir := a.sharedDir()
	v := &a.mcpv
	if dir == "" {
		v.old, v.oldRead = nil, true
		return
	}
	a.background(func() {
		b, err := readNoFollow(a.Files, filepath.Join(dir, ".credentials.json"))
		var old []mcp.OldSignIn
		if err == nil {
			old = mcp.OldSignIns(b)
		}
		a.post(func() { v.old, v.oldRead = old, true })
	})
}

func (a *App) RemoveMCPOldSignIn(key string) {
	dir := a.sharedDir()
	if dir == "" {
		return
	}
	a.background(func() {
		path := filepath.Join(dir, ".credentials.json")
		b, err := readNoFollow(a.Files, path)
		if err == nil {
			b, err = mcp.WithoutOldSignIn(b, key)
		}
		if err == nil {
			err = replaceNoFollow(a.Files, path, b)
		}
		a.post(func() {
			if err != nil {
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "The old sign-in wasn't removed", Body: secretWords(err)}})
			}
			a.RefreshMCPOldSignIns()
		})
	})
}

func readNoFollow(fsys files.FS, path string) ([]byte, error) {
	f, err := fsys.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New(path + " is not a file")
	}
	return io.ReadAll(io.LimitReader(f, credentialsMax))
}

func replaceNoFollow(fsys files.FS, path string, b []byte) error {
	tmp, err := fsys.CreateTemp(filepath.Dir(path), ".bento-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(b)
	if err == nil {
		err = tmp.Chmod(0o600)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = fsys.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = fsys.Remove(tmp.Name())
	}
	return err
}
