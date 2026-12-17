package app

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/mcp"
)

const googleFilesEvery = 3 * time.Second

type googleFiles struct {
	downloads []mcp.GoogleClient
	denied    bool
	readAt    time.Time
	reading   bool
	chosen    map[string]mcp.GoogleClient
	choosing  map[string]bool
}

func (a *App) MCPGoogleClients(chosen string) mcp.GoogleClients {
	g := &a.mcpv.google
	now := a.now()
	if !g.reading && now.Sub(g.readAt) >= googleFilesEvery {
		g.reading = true
		fsys := a.Files
		a.background(func() {
			found, denied := readGoogleDownloads(fsys)
			a.post(func() {
				g.downloads, g.denied, g.readAt, g.reading = found, denied, a.now(), false
			})
		})
	}
	out := mcp.GoogleClients{Downloads: g.downloads, Denied: g.denied}
	if chosen = strings.TrimSpace(chosen); chosen != "" {
		path := expandPath(a.Files, chosen)
		if c, ok := g.chosen[path]; ok {
			out.Chosen = c
		} else if !g.choosing[path] {
			if g.choosing == nil {
				g.choosing, g.chosen = map[string]bool{}, map[string]mcp.GoogleClient{}
			}
			g.choosing[path] = true
			fsys := a.Files
			a.background(func() {
				c := readGoogleClient(fsys, path)
				a.post(func() { g.chosen[path], g.choosing[path] = c, false })
			})
		}
	}
	return out
}

type googleFS interface {
	UserHomeDir() (string, error)
	ReadDir(name string) ([]fs.DirEntry, error)
	Stat(name string) (fs.FileInfo, error)
	ReadFile(name string) ([]byte, error)
}

func readGoogleDownloads(fsys googleFS) ([]mcp.GoogleClient, bool) {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return nil, false
	}
	dir := filepath.Join(home, "Downloads")
	entries, err := fsys.ReadDir(dir)
	if errors.Is(err, fs.ErrPermission) {
		return nil, true
	}
	var out []mcp.GoogleClient
	for _, e := range entries {
		if e.IsDir() || !mcp.IsGoogleClientName(e.Name()) {
			continue
		}
		out = append(out, readGoogleClient(fsys, filepath.Join(dir, e.Name())))
	}
	mcp.NewestFirst(out)
	return out, false
}

func readGoogleClient(fsys googleFS, path string) mcp.GoogleClient {
	c := mcp.GoogleClient{Path: path, Name: filepath.Base(path)}
	st, err := fsys.Stat(path)
	if err != nil {
		c.Err = "it can't be read"
		if errors.Is(err, fs.ErrPermission) {
			c.Err = "macOS keeps it from bento"
		}
		return c
	}
	c.Mod = st.ModTime()
	if st.Size() > mcp.GoogleClientMax {
		c.Err = mcp.ErrNotGoogleClient.Error()
		return c
	}
	b, err := fsys.ReadFile(path)
	if err != nil {
		c.Err = "it can't be read"
		return c
	}
	if c.ClientID, c.Secret, err = mcp.ParseGoogleClient(b); err != nil {
		c.Err = err.Error()
	}
	return c
}
