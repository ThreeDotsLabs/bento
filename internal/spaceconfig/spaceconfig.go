package spaceconfig

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/pelletier/go-toml/v2"
)

const Dir = ".bento"

const (
	SharedFile = "space.toml"
	LocalFile  = "space.local.toml"
	gitignore  = ".gitignore"
)

const (
	DefaultCommand = "claude"
	DefaultDir     = "."
)

type Layer int

const (
	LayerDefault Layer = iota
	LayerShared
	LayerLocal
)

type Agent struct {
	Command string
	Dir     string
	Effort  string
}

var DefaultAgent = Agent{Command: DefaultCommand, Dir: DefaultDir}

type Config struct {
	Agent                            Agent
	CommandFrom, DirFrom, EffortFrom Layer
	Project                          Agent
	Run, RunProject                  string
	RunFrom                          Layer
	Review                           Review
	Compose                          Compose
	WorktreePath                     string
}

func (c Config) Stored() bool { return c.CommandFrom != LayerDefault || c.DirFrom != LayerDefault }

func (c Config) Personal() bool { return c.CommandFrom == LayerLocal || c.DirFrom == LayerLocal }

type FileError struct {
	Path string
	Line int
	Msg  string
}

func (e *FileError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("%s line %d: %s", e.Path, e.Line, e.Msg)
	}
	return fmt.Sprintf("%s: %s", e.Path, e.Msg)
}

func (e *FileError) Place() (path string, line int, msg string) { return e.Path, e.Line, e.Msg }

type fileAgent struct {
	Command *string `toml:"command"`
	Dir     *string `toml:"dir"`
}

type fileDoc struct {
	Agent   fileAgent   `toml:"agent"`
	Review  fileReview  `toml:"review"`
	Compose fileCompose `toml:"compose"`
}

func Load(fsys files.FS, root string) (Config, error) {
	shared, err := readDoc(fsys, root, SharedFile)
	if err != nil {
		return defaultConfig(), err
	}
	local, err := readDoc(fsys, root, LocalFile)
	if err != nil {
		return defaultConfig(), err
	}
	c := defaultConfig()
	if v := shared.Agent.Command; v != nil {
		c.Agent.Command, c.CommandFrom, c.Project.Command = *v, LayerShared, *v
	}
	if v := shared.Agent.Dir; v != nil {
		c.Agent.Dir, c.DirFrom, c.Project.Dir = *v, LayerShared, *v
	}
	if v := local.Agent.Command; v != nil {
		c.Agent.Command, c.CommandFrom = *v, LayerLocal
	}
	if v := local.Agent.Dir; v != nil {
		c.Agent.Dir, c.DirFrom = *v, LayerLocal
	}
	for _, l := range []struct {
		name  string
		doc   fileDoc
		layer Layer
	}{{SharedFile, shared, LayerShared}, {LocalFile, local, LayerLocal}} {
		rel := filepath.Join(Dir, l.name)
		b, _ := fsys.ReadFile(filepath.Join(root, rel))
		d, err := readReview(fsys, root, l.layer, rel, b, l.doc.Review)
		if err != nil {
			return defaultConfig(), err
		}
		c.Review.merge(d, l.layer)
		if err := checkCompose(rel, b, l.doc.Compose); err != nil {
			return defaultConfig(), err
		}
		c.Compose.merge(l.doc.Compose)
	}
	return c, nil
}

func defaultConfig() Config {
	return Config{Agent: DefaultAgent, Project: DefaultAgent}
}

func readDoc(fsys files.FS, root, name string) (fileDoc, error) {
	var doc fileDoc
	rel := filepath.Join(Dir, name)
	b, err := fsys.ReadFile(filepath.Join(root, rel))
	if errors.Is(err, os.ErrNotExist) {
		return doc, nil
	}
	if err != nil {
		return doc, &FileError{Path: rel, Msg: err.Error()}
	}
	if err := toml.NewDecoder(bytes.NewReader(b)).DisallowUnknownFields().Decode(&doc); err != nil {
		return doc, decodeError(rel, err)
	}
	if v := doc.Agent.Command; v != nil && strings.TrimSpace(*v) == "" {
		return doc, &FileError{Path: rel, Line: keyLine(b, "command"), Msg: "command must not be empty"}
	}
	if v := doc.Agent.Dir; v != nil {
		if err := CheckDir(*v); err != nil {
			return doc, &FileError{Path: rel, Line: keyLine(b, "dir"), Msg: err.Error()}
		}
	}
	return doc, nil
}

func decodeError(rel string, err error) error {
	var strict *toml.StrictMissingError
	if errors.As(err, &strict) && len(strict.Errors) > 0 {
		e := strict.Errors[0]
		line, _ := e.Position()
		return &FileError{Path: rel, Line: line, Msg: fmt.Sprintf("unknown key %q", strings.Join(e.Key(), "."))}
	}
	var dec *toml.DecodeError
	if errors.As(err, &dec) {
		line, _ := dec.Position()
		return &FileError{Path: rel, Line: line, Msg: strings.TrimPrefix(dec.Error(), "toml: ")}
	}
	return &FileError{Path: rel, Msg: strings.TrimPrefix(err.Error(), "toml: ")}
}

func keyLine(b []byte, key string) int {
	lines := splitLines(string(b))
	start, end := section(lines, "agent")
	if start < 0 {
		return 0
	}
	if i := findKey(lines, start, end, key); i >= 0 {
		return i + 1
	}
	return 0
}

func CheckDir(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return errors.New("dir must not be empty (use \".\" for the worktree root)")
	}
	if filepath.IsAbs(dir) || strings.HasPrefix(dir, "~") {
		return errors.New("dir must be relative to the worktree")
	}
	if !filepath.IsLocal(dir) {
		return errors.New("dir must stay inside the worktree")
	}
	return nil
}

func ResolveDir(fsys files.FS, worktree, dir string) (string, error) {
	if err := CheckDir(dir); err != nil {
		return "", err
	}
	p := filepath.Join(worktree, dir)
	st, err := fsys.Stat(p)
	if err != nil || !st.IsDir() {
		return "", fmt.Errorf("%s doesn't exist in this worktree", dir)
	}
	return p, nil
}

func Save(fsys files.FS, root string, a Agent, shared bool) error {
	if st, err := fsys.Stat(root); err != nil || !st.IsDir() {
		return &FileError{Path: root, Msg: "repository directory not found"}
	}
	cur, err := Load(fsys, root)
	if err != nil {
		return err
	}
	if shared {
		if err := edit(fsys, root, SharedFile, map[string]string{
			"command": orEmpty(a.Command, DefaultCommand),
			"dir":     orEmpty(a.Dir, DefaultDir),
		}); err != nil {
			return err
		}
		return edit(fsys, root, LocalFile, map[string]string{"command": "", "dir": ""})
	}
	return edit(fsys, root, LocalFile, map[string]string{
		"command": orEmpty(a.Command, cur.Project.Command),
		"dir":     orEmpty(a.Dir, cur.Project.Dir),
	})
}

func orEmpty(v, implied string) string {
	if v == implied {
		return ""
	}
	return v
}

func edit(fsys files.FS, root, name string, values map[string]string) error {
	rel := filepath.Join(Dir, name)
	path := filepath.Join(root, rel)
	b, err := fsys.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return &FileError{Path: rel, Msg: err.Error()}
	}
	exists := err == nil
	src := string(b)
	out := src
	for _, key := range []string{"command", "dir"} {
		v, ok := values[key]
		if !ok {
			continue
		}
		out, err = setKey(out, "agent", key, v)
		if err != nil {
			return &FileError{Path: rel, Msg: err.Error()}
		}
	}
	if out == src || !exists && strings.TrimSpace(out) == "" {
		return nil
	}
	if err := verify(out, values); err != nil {
		return &FileError{Path: rel, Msg: err.Error()}
	}
	if err := fsys.MkdirAll(filepath.Join(root, Dir), 0o755); err != nil {
		return &FileError{Path: Dir, Msg: err.Error()}
	}
	if err := ensureGitignore(fsys, root); err != nil {
		return err
	}
	if err := writeAtomic(fsys, path, []byte(out)); err != nil {
		return &FileError{Path: rel, Msg: err.Error()}
	}
	return nil
}

func verify(out string, values map[string]string) error {
	var doc fileDoc
	if err := toml.NewDecoder(strings.NewReader(out)).DisallowUnknownFields().Decode(&doc); err != nil {
		return fmt.Errorf("can't edit this file automatically (%s); write the keys as key = \"value\" under [agent]", strings.TrimPrefix(err.Error(), "toml: "))
	}
	got := map[string]*string{"command": doc.Agent.Command, "dir": doc.Agent.Dir}
	for key, want := range values {
		v := got[key]
		if want == "" && v == nil || v != nil && *v == want {
			continue
		}
		return fmt.Errorf("can't edit agent.%s automatically; write it as %s = \"…\" under [agent]", key, key)
	}
	return nil
}

const gitignoreContent = "# Written by the app: personal space settings stay out of git.\n*.local.toml\n.gitignore\n"

func ensureGitignore(fsys files.FS, root string) error {
	rel := filepath.Join(Dir, gitignore)
	path := filepath.Join(root, rel)
	if _, err := fsys.Stat(path); err == nil {
		return nil
	}
	if err := fsys.WriteFile(path, []byte(gitignoreContent), 0o644); err != nil {
		return &FileError{Path: rel, Msg: err.Error()}
	}
	return nil
}

func writeAtomic(fsys files.FS, path string, b []byte) error {
	mode := os.FileMode(0o644)
	if st, err := fsys.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	f, err := fsys.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer fsys.Remove(f.Name())
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(mode); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return fsys.Rename(f.Name(), path)
}

const (
	DirsDepth = 2
	DirsLimit = 200
)

var skipDirs = map[string]bool{"node_modules": true, "vendor": true, "target": true, "dist": true, "build": true}

func Dirs(fsys files.FS, root string) []string {
	var out []string
	var walk func(rel string, depth int)
	walk = func(rel string, depth int) {
		entries, err := fsys.ReadDir(filepath.Join(root, rel))
		if err != nil {
			return
		}
		for _, e := range entries {
			name := e.Name()
			if !e.IsDir() || strings.HasPrefix(name, ".") || skipDirs[name] || len(out) >= DirsLimit {
				continue
			}
			p := filepath.Join(rel, name)
			out = append(out, p)
			if depth < DirsDepth {
				walk(p, depth+1)
			}
		}
	}
	walk("", 1)
	return out
}
