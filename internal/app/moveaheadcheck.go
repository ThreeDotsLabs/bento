package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func (s continueSide) check(step, outcome string) {
	if s.checked != nil && s.pass != nil {
		s.checked(step, outcome)
	}
}

type toolsSaid struct {
	w     io.Writer
	mu    sync.Mutex
	there bool
}

func (t *toolsSaid) Write(b []byte) (int, error) {
	if strings.Contains(string(b), strings.TrimSpace(core.RemEnvToolsThere)) {
		t.mu.Lock()
		t.there = true
		t.mu.Unlock()
	}
	return t.w.Write(b)
}

func (t *toolsSaid) outcome() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.there {
		return "same: every tool is there, by its SHA-256"
	}
	return "installed again: what was missing from its volume there"
}

func (a *App) moveCheckedBy(pane core.ID, session string) func(step, outcome string) {
	return func(step, outcome string) {
		a.post(func() {
			for _, run := range a.continues {
				if run.pass == nil || !(run.pane == pane || session != "" && run.pc.Session == session) {
					continue
				}
				a.logMove(run, "checked again: "+step+": "+outcome, nil)
				return
			}
		})
	}
}

func (a *App) conversationFromAgain(ctx context.Context, h core.RemEnv, c remEnvCopy, ahead aheadDid) (string, error) {
	file := ahead.convFile
	before := int64(-1)
	if file != "" {
		if data, err := readTranscript(a.Files, file); err == nil {
			before = int64(len(data))
			if sha256.Sum256(data) == ahead.conv.sum {
				if err := a.rewrittenThere(ctx, h, c, file, data); err != nil {
					return "", err
				}
			}
		}
	}
	if err := a.copyRemEnvConversations(ctx, h, c); err != nil {
		return "", err
	}
	if file == "" {
		return "brought: nothing went ahead", nil
	}
	data, err := readTranscript(a.Files, file)
	if err != nil {
		return "", err
	}
	switch now := int64(len(data)); {
	case sha256.Sum256(data) == ahead.conv.sum:
		return "same: " + remenv.MB(now), nil
	case before == ahead.conv.n && now > before && sha256.Sum256(data[:before]) == ahead.conv.sum:
		return "brought again: its last " + remenv.MB(now-before), nil
	default:
		return "brought again whole: " + h.Name + "'s copy was rewritten since · " + remenv.MB(now), nil
	}
}

func (a *App) rewrittenThere(ctx context.Context, h core.RemEnv, c remEnvCopy, mac string, ours []byte) error {
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		return err
	}
	defer release()
	p := path.Join(c.cfg, "projects", c.folder, filepath.Base(mac))
	rewritten, err := copyRewrittenThere(ctx, api, p, ours)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || !rewritten {
		return err
	}
	m, err := openMacFolder(a.Files, filepath.Dir(c.mac))
	if err != nil {
		return err
	}
	defer m.Close()
	return a.takeThereKeepMac(ctx, api, m, p, mac, h.Name)
}

func copyRewrittenThere(ctx context.Context, api remoteFiles, p string, ours []byte) (bool, error) {
	n := int64(len(ours))
	from := max(n-copyTail, 0)
	data, total, err := api.ReadFileAt(ctx, p, from)
	if err != nil {
		return false, err
	}
	if total < n {
		return true, nil
	}
	return !bytes.HasPrefix(data, ours[from:]), nil
}

func (a *App) memoryFromAgain(ctx context.Context, h core.RemEnv, c remEnvCopy, dst string, ours map[string][32]byte) (string, error) {
	if c.codex {
		return "", nil
	}
	home, err := a.macClaudeHome()
	if err != nil {
		return "", err
	}
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		return "", err
	}
	defer release()
	m, err := openMacFolder(a.Files, filepath.Join(home, "projects"))
	if err != nil {
		return "", err
	}
	defer m.Close()
	wrote, err := a.mergeMemoryOver(ctx, api, path.Join(c.cfg, "projects", c.folder, "memory"), m, filepath.Join(home, "projects", sandbox.ProjectDirName(dst), "memory"), h.Name, ours)
	if err != nil {
		return "", err
	}
	if len(wrote) == 0 {
		return "same", nil
	}
	return "brought again: " + plural(len(wrote), "file", "files"), nil
}

const copyTail = 64 << 10

func copyThereIs(ctx context.Context, api remenv.API, file string, went []byte) (string, error) {
	from := max(int64(len(went))-copyTail, 0)
	data, size, err := api.ReadFileAt(ctx, file, from)
	if errors.Is(err, fs.ErrNotExist) {
		return "the copy there is gone", nil
	}
	if err != nil {
		return "", err
	}
	if size != int64(len(went)) {
		return "the copy there is " + remenv.MB(size) + ", not the " + remenv.MB(int64(len(went))) + " that went ahead", nil
	}
	if !bytes.Equal(data, went[from:]) {
		return "the copy there isn't what went ahead", nil
	}
	return "", nil
}
