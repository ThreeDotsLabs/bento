package app

import (
	"context"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) removeStaleGitLock(common string, began time.Time) bool {
	lock := filepath.Join(common, "index.lock")
	st, err := a.Files.Stat(lock)
	if err != nil || st.ModTime().Before(began) {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), lsofWait)
	defer cancel()
	if held, known := a.remEnvFacts().heldOpen(ctx, lock); held || !known {
		return false
	}
	return a.Files.Remove(lock) == nil
}

const lsofWait = 30 * time.Second

const GitLockRemoved = "bento removed .git/index.lock"

func (a *App) clearGitLock(c sandboxContainer) {
	if !a.removeStaleGitLock(c.gitCommon, c.began) {
		return
	}
	a.post(func() {
		_, wt, _, _ := a.State.Pane(c.pane)
		a.apply(a.now(), core.AddNotice{Notice: core.Notice{WorktreeID: wt.ID, Info: true,
			Title: GitLockRemoved,
			Body:  "An agent's sandbox stopped mid-command in the main checkout and left .git/index.lock behind. No git process was using it.",
			Until: a.now().Add(refusedFor)}})
	})
}
