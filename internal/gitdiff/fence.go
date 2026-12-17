package gitdiff

import (
	"bufio"
	"bytes"
	"path/filepath"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func fencedRoot(fsys files.FS, dir string) (files.Root, error) {
	r, err := fsys.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	f, err := files.Fence(r, gitFolders(fsys, dir)...)
	if err != nil {
		r.Close()
		return nil, err
	}
	return f, nil
}

func gitFolders(fsys files.FS, dir string) []string {
	dotGit := filepath.Join(dir, ".git")
	out := []string{dotGit}
	r, err := fsys.OpenRoot(dir)
	if err != nil {
		return out
	}
	defer r.Close()
	info, err := r.Lstat(".git")
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return out
	}
	f, err := files.OpenPlain(r, ".git")
	if err != nil {
		return out
	}
	b, err := files.ReadAllMax(f, dotGit, 4096)
	f.Close()
	if err != nil {
		return out
	}
	line, _, _ := bufio.NewReader(bytes.NewReader(b)).ReadLine()
	gitdir, ok := strings.CutPrefix(strings.TrimSpace(string(line)), "gitdir:")
	if !ok {
		return out
	}
	gitdir = strings.TrimSpace(gitdir)
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(dir, gitdir)
	}
	gitdir = whereDirIs(dir, gitdir)
	out = append(out, gitdir)
	if c, err := files.ReadUnder(fsys, gitdir, "commondir", 4096); err == nil {
		common := strings.TrimSpace(string(c))
		if !filepath.IsAbs(common) {
			common = filepath.Join(gitdir, common)
		}
		out = append(out, filepath.Clean(whereDirIs(dir, common)))
	}
	return out
}

func whereDirIs(dir, p string) string {
	if id, _, there := remenv.SplitRemEnvPath(dir); there {
		return remenv.ListedPath(id, p)
	}
	return p
}

const SettingsDir = ".bento"

func InSettings(rel string) bool {
	first, _, _ := strings.Cut(filepath.ToSlash(filepath.Clean(rel)), "/")
	return strings.EqualFold(norm.NFC.String(first), SettingsDir)
}

type SettingsError struct{ Path string }

func (e SettingsError) Error() string {
	return e.Path + " stays: a move never writes Bento's settings in the worktree it goes to, but for files git keeps there. Leave it out of the move"
}

func gitRoot(fsys files.FS, dir string) (files.Root, error) { return files.OpenFenced(fsys, dir) }
