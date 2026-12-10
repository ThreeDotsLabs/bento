package inspect

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type ConversationsIn struct {
	Projects          string
	StartDir, ForkDir string
	Spaces            []sandbox.SpaceFolders
	Space             int
	Mode              core.WorktreesMode
}

func Conversations(fsys files.FS, in ConversationsIn) ([]sandbox.ConversationFolder, error) {
	if in.Space < 0 || in.Space >= len(in.Spaces) {
		return nil, fmt.Errorf("space %d isn't among the %d spaces, so which conversations are its own isn't known", in.Space, len(in.Spaces))
	}
	seen := map[string]bool{}
	var out []sandbox.ConversationFolder
	made := func(dir string, of sandbox.ConversationsOf) error {
		name := sandbox.ProjectDirName(dir)
		if seen[name] {
			return nil
		}
		path := filepath.Join(in.Projects, name)
		if err := fsys.MkdirAll(path, 0o700); err != nil {
			return err
		}
		if st, err := fsys.Lstat(path); err != nil {
			return err
		} else if !st.IsDir() {
			return fmt.Errorf("%s is a link or a file, not a folder: bento doesn't follow it", path)
		}
		if err := keep(fsys, path); err != nil {
			return err
		}
		seen[name] = true
		out = append(out, sandbox.ConversationFolder{Name: name, Path: path, Of: of})
		return nil
	}
	if err := made(in.StartDir, sandbox.OfThisWorktree); err != nil {
		return nil, err
	}
	if in.ForkDir != "" {
		if err := made(in.ForkDir, sandbox.OfTheFork); err != nil {
			return nil, err
		}
	}
	if in.Mode == core.WorktreesHidden {
		return out, nil
	}
	entries, err := fsys.ReadDir(in.Projects)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	own := in.Spaces[in.Space]
	worktrees := map[string]bool{}
	for _, p := range slices.Concat(own.Mains, own.Worktrees) {
		worktrees[sandbox.ProjectDirName(p)] = true
	}
	var rest []sandbox.ConversationFolder
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || seen[name] {
			continue
		}
		dir := filepath.Join(in.Projects, name)
		if sandbox.FolderOwner(in.Spaces, name, func() []sandbox.Cwd { return TranscriptCwds(fsys, dir) }) != in.Space {
			continue
		}
		of := sandbox.OfARemovedWorktree
		if worktrees[name] {
			of = sandbox.OfAWorktree
		}
		rest = append(rest, sandbox.ConversationFolder{Name: name, Path: dir, Of: of})
	}
	sort.Slice(rest, func(i, j int) bool { return rest[i].Name < rest[j].Name })
	return append(out, rest...), nil
}

const KeepFile = ".bento-keep"

func keep(fsys files.FS, dir string) error {
	f, err := fsys.OpenFile(filepath.Join(dir, KeepFile), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = io.WriteString(f, "bento keeps this folder of conversations: Claude Code removes an empty one, under a sandbox that mounts it.\n")
	return errors.Join(err, f.Close())
}

const (
	cwdTranscripts = 3
	cwdHead        = 256 << 10
)

func TranscriptCwds(fsys files.FS, dir string) []sandbox.Cwd {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []sandbox.Cwd
	read := 0
	for _, e := range entries {
		if read == cwdTranscripts {
			break
		}
		if !e.Type().IsRegular() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		read++
		cwd := headCwd(fsys, filepath.Join(dir, e.Name()))
		if cwd == "" {
			continue
		}
		_, err := fsys.Stat(cwd)
		out = append(out, sandbox.Cwd{Path: cwd, Exists: !errors.Is(err, fs.ErrNotExist)})
	}
	return out
}

func headCwd(fsys files.FS, file string) string {
	f, err := fsys.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	lines := bufio.NewScanner(io.LimitReader(f, cwdHead))
	lines.Buffer(make([]byte, 0, 64<<10), cwdHead)
	for lines.Scan() {
		var line struct {
			Cwd string `json:"cwd"`
		}
		if json.Unmarshal(lines.Bytes(), &line) == nil && filepath.IsAbs(line.Cwd) {
			return line.Cwd
		}
	}
	return ""
}
