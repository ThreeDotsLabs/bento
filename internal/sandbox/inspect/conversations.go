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
	if err := fsys.MkdirAll(in.Projects, 0o700); err != nil {
		return nil, err
	}
	root, err := files.OpenFenced(fsys, in.Projects)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	seen := map[string]bool{}
	var out []sandbox.ConversationFolder
	made := func(dir string, of sandbox.ConversationsOf) error {
		name := sandbox.ProjectDirName(dir)
		if seen[name] {
			return nil
		}
		path := filepath.Join(in.Projects, name)
		notFolder := fmt.Errorf("%s is a link or a file, not a folder: bento doesn't follow it", path)
		if err := root.MkdirAll(name, 0o700); errors.Is(err, files.ErrFenced) {
			return notFolder
		} else if err != nil {
			return err
		}
		if st, err := root.Lstat(name); err != nil {
			return err
		} else if !st.IsDir() {
			return notFolder
		}
		if err := keep(root, name); err != nil {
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
	entries, err := files.ReadDirIn(root, ".")
	if err != nil {
		return nil, err
	}
	own := in.Spaces[in.Space]
	worktrees := map[string]bool{}
	for _, p := range slices.Concat(own.Mains, own.Worktrees) {
		worktrees[sandbox.ProjectDirName(p)] = true
	}
	owners := sandbox.NewFolderOwners(in.Spaces)
	var rest []sandbox.ConversationFolder
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || seen[name] {
			continue
		}
		dir := filepath.Join(in.Projects, name)
		if owners.Of(name, func() []sandbox.Cwd { return transcriptCwdsIn(fsys, root, name) }) != in.Space {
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

func keep(root files.Root, name string) error {
	f, err := root.OpenFile(filepath.Join(name, KeepFile), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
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
	root, err := files.OpenFenced(fsys, filepath.Dir(dir))
	if err != nil {
		return nil
	}
	defer root.Close()
	return transcriptCwdsIn(fsys, root, filepath.Base(dir))
}

func transcriptCwdsIn(fsys files.FS, root files.Root, name string) []sandbox.Cwd {
	entries, err := files.ReadDirIn(root, name)
	if err != nil {
		return nil
	}
	afterTranscriptList()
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
		cwd := headCwd(root, filepath.Join(name, e.Name()))
		if cwd == "" {
			continue
		}
		_, err := fsys.Lstat(cwd)
		out = append(out, sandbox.Cwd{Path: cwd, Exists: !errors.Is(err, fs.ErrNotExist)})
	}
	return out
}

var afterTranscriptList = func() {}

func headCwd(root files.Root, name string) string {
	f, err := files.OpenPlain(root, name)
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
