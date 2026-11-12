package shellinteg

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

//go:embed all:files
var startup embed.FS

func Install(fsys files.FS, dir string) error {
	return fs.WalkDir(startup, "files", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel("files", path)
		dst := filepath.Join(dir, rel)
		if d.IsDir() {
			return fsys.MkdirAll(dst, 0o755)
		}
		want, err := startup.ReadFile(path)
		if err != nil {
			return err
		}
		if have, err := fsys.ReadFile(dst); err == nil && bytes.Equal(have, want) {
			return nil
		}
		if err := fsys.WriteFile(dst, want, 0o644); err != nil {
			return fmt.Errorf("writing the shell integration: %w", err)
		}
		return nil
	})
}

type Start struct {
	Args []string
	Env  []string
}

func Name(shell string) string {
	return strings.TrimPrefix(filepath.Base(shell), "-")
}

func Supported(shell string) bool {
	switch Name(shell) {
	case "zsh", "bash", "fish":
		return true
	}
	return false
}

func For(dir, shell string, getenv func(string) string) (s Start, ok bool) {
	s.Env = []string{"BENTO_SHELL_INTEGRATION_DIR=" + dir}
	switch Name(shell) {
	case "zsh":
		if z, set := lookup(getenv, "ZDOTDIR"); set {
			s.Env = append(s.Env, "BENTO_ZSH_ZDOTDIR="+z)
		}
		s.Env = append(s.Env, "ZDOTDIR="+filepath.Join(dir, "zsh"))
	case "bash":
		s.Args = []string{"--rcfile", filepath.Join(dir, "bash", "bento.bash")}
	case "fish":
		data := "/usr/local/share:/usr/share"
		if x, set := lookup(getenv, "XDG_DATA_DIRS"); set && x != "" {
			s.Env = append(s.Env, "BENTO_FISH_XDG_DATA_DIRS="+x)
			data = x
		}
		s.Env = append(s.Env, "XDG_DATA_DIRS="+dir+":"+data)
	default:
		return Start{}, false
	}
	return s, true
}

func ForLogin(dir, shell string, getenv func(string) string) (s Start, ok bool) {
	if s, ok = For(dir, shell, getenv); !ok {
		return s, false
	}
	if Name(shell) == "bash" {
		s.Env = append(s.Env, "BENTO_BASH_LOGIN=1")
	} else {
		s.Args = append(s.Args, "-l")
	}
	return s, true
}

func lookup(getenv func(string) string, key string) (string, bool) {
	v := getenv(key)
	return v, v != ""
}
