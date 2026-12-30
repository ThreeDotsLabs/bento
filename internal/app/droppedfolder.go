package app

import (
	"errors"
	"path/filepath"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) addDropped(c core.AddDropped) {
	a.background(func() {
		folders := a.droppedFolders(c.Paths)
		a.post(func() {
			if len(folders) == 0 && c.Asked && len(c.Paths) > 0 {
				folders = c.Paths[:1]
			}
			a.addDroppedFolders(folders, c.Behind)
		})
	})
}

func (a *App) addDroppedFolders(dirs []string, behind bool) {
	if len(dirs) == 0 {
		return
	}
	dir := filepath.Clean(dirs[0])
	a.placeFolder(dir, core.FirstSheetAdded, func(p placed) {
		a.sayDropped(dir, p, behind)
		a.addDroppedFolders(dirs[1:], behind)
	})
}

func (a *App) droppedFolders(paths []string) []string {
	files, ok := answersIn("reading what was dropped", folderLookFor, func() map[string]bool {
		files := map[string]bool{}
		for _, p := range paths {
			if st, err := a.Files.Stat(p); err == nil && !st.IsDir() {
				files[p] = true
			}
		}
		return files
	})
	if !ok {
		return paths
	}
	return slices.DeleteFunc(slices.Clone(paths), func(p string) bool { return files[p] })
}

func (a *App) LookForFolders(paths []string, then func(bool)) {
	a.background(func() { then(len(a.droppedFolders(paths)) > 0) })
}

func (a *App) sayDropped(dir string, p placed, behind bool) {
	n := core.Notice{Title: "Couldn't add " + filepath.Base(dir)}
	switch {
	case errors.Is(p.err, errHomeNoProject):
		n.Body = core.HomeNoProjectDropped
	case p.err != nil:
		n.Body = errSentence(p.err)
	case !p.there:
		a.count(func(u *reportpb.Usage) { u.NewSpace.ProjectFrom.Dropped++ })
		return
	case !behind:
		return
	default:
		n = core.Notice{Title: heldPlaceName(p.space, p.worktree) + " is in bento already", Info: true, Until: a.now().Add(DoneNoticeFor)}
	}
	a.apply(a.now(), core.AddNotice{Notice: n})
}
