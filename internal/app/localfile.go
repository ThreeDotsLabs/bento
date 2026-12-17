package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func (a *App) localFor(sp core.Space) {
	if sp.Path == "" {
		return
	}
	root := expandPath(a.Files, sp.Path)
	if _, ok := spacefile.LocalOf(root); ok {
		return
	}
	spacefile.SetLocal(root, spacefile.Local{Verdict: spacefile.LocalAsking, Store: a.localStore(root)})
}

func (a *App) localStore(root string) string {
	if a.LocalFilesDir == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(filepath.Clean(root)))
	return filepath.Join(a.LocalFilesDir, hex.EncodeToString(sum[:8]), spacefile.LocalName)
}

type localAnswer struct {
	verdict spacefile.LocalVerdict
	finding *core.LocalFinding
	there   bool
}

func (a *App) askGitLocal(root string) localAnswer {
	rel := filepath.ToSlash(spacefile.Mine.Rel())
	own := filepath.Join(root, spacefile.Mine.Rel())
	ans := localAnswer{verdict: spacefile.LocalMine}
	_, err := a.Files.Lstat(own)
	ans.there = err == nil
	if store := a.localStore(root); store != "" {
		if _, err := a.Files.Lstat(store); err == nil {
			ans.there = true
		}
	}
	for _, p := range []string{spacefile.Dir, spacefile.Mine.Rel()} {
		if st, err := a.Files.Lstat(filepath.Join(root, p)); err == nil && st.Mode()&fs.ModeSymlink != 0 {
			ans.verdict = spacefile.LocalTracked
			ans.finding = &core.LocalFinding{Path: rel, Why: filepath.ToSlash(p) + " is a link: " + rel + " is read as yours only as a file of its own"}
			return ans
		}
	}
	top, ok := gitTop(a.Files, filepath.Dir(own))
	if !ok {
		return ans
	}
	inTop, err := filepath.Rel(top, own)
	if err != nil {
		inTop = rel
	}
	inTop = filepath.ToSlash(inTop)
	tracked, err := a.gitAt(top).Tracked(context.Background(), ":(icase)"+inTop)
	switch {
	case errors.Is(err, git.ErrNotARepository):
	case err != nil:
		ans.verdict = spacefile.LocalUnasked
		ans.finding = &core.LocalFinding{Path: rel, Why: "git couldn't say whether it tracks " + rel + ": " + err.Error()}
	case slices.ContainsFunc(tracked, func(m string) bool { return m == inTop || sameOpened(a.Files, filepath.Join(top, m), own) }):
		ans.verdict = spacefile.LocalTracked
		ans.finding = &core.LocalFinding{Path: rel, Why: "git tracks " + rel + ": it is the repository's, not yours", Fix: "git rm --cached " + rel}
	}
	return ans
}

func gitTop(fsys files.FS, root string) (string, bool) {
	for dir := filepath.Clean(root); ; {
		if worktree.GitAt(fsys, dir) {
			return dir, true
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", false
		}
		dir = up
	}
}

func sameOpened(fsys files.FS, a, b string) bool {
	x, err := fsys.Stat(a)
	if err != nil {
		return false
	}
	y, err := fsys.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(x, y)
}

func (a *App) askLocal(sp core.Space) {
	if sp.Path == "" || a.localAsking[sp.ID] {
		return
	}
	if a.localAsking == nil {
		a.localAsking = map[core.ID]bool{}
	}
	a.localAsking[sp.ID] = true
	root := expandPath(a.Files, sp.Path)
	a.background(func() {
		ans := a.askGitLocal(root)
		a.post(func() {
			delete(a.localAsking, sp.ID)
			a.settleLocal(a.now(), sp.ID, root, ans, true)
		})
	})
}

func (a *App) settleLocal(now time.Time, id core.ID, root string, ans localAnswer, reread bool) {
	sp, ok := a.State.Space(id)
	if !ok {
		return
	}
	if (sp.LocalFinding == nil) != (ans.finding == nil) || ans.finding != nil && *ans.finding != *sp.LocalFinding {
		a.apply(now, core.SetLocalFinding{SpaceID: id, Finding: ans.finding})
	}
	was, known := spacefile.LocalOf(root)
	if known && was.Verdict == ans.verdict {
		return
	}
	spacefile.SetLocal(root, spacefile.Local{Verdict: ans.verdict, Store: a.localStore(root)})
	if !reread || !ans.there {
		return
	}
	if err := a.loadSpaceFile(now, id); err != nil {
		a.apply(now, unreadNotice(sp, err))
	}
}
