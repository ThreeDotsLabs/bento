package shellinteg

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type CauseKind uint8

const (
	CauseUnknown CauseKind = iota
	CausePath
	CauseAlias
	CauseFullPath
)

type Cause struct {
	Kind    CauseKind
	File    string
	Line    int
	Text    string
	Dir     string
	Program string
	Looked  []string
	Fix     *Fix
}

type Fix struct {
	File    string
	Line    int
	Text    string
	Present bool
}

const (
	FixLineSh   = `[ -n "$BENTO_TYPED_DIR" ] && export PATH="$BENTO_TYPED_DIR:$PATH"  # bento: claude typed in bento's tabs runs as its agent`
	FixLineFish = `set -q BENTO_TYPED_DIR; and fish_add_path --path --prepend --move $BENTO_TYPED_DIR`
)

type UserShell struct {
	Name       string
	Home       string
	ZDotDir    string
	ConfigHome string
}

func (u UserShell) Startup(fsys files.FS) []string {
	switch u.Name {
	case "zsh":
		dot := u.zdot()
		return slices.Compact([]string{filepath.Join(u.Home, ".zshenv"), filepath.Join(dot, ".zshenv"), filepath.Join(dot, ".zprofile"), filepath.Join(dot, ".zshrc"), filepath.Join(dot, ".zlogin")})
	case "bash":
		return []string{filepath.Join(u.Home, ".bash_profile"), filepath.Join(u.Home, ".bash_login"), filepath.Join(u.Home, ".profile"), filepath.Join(u.Home, ".bashrc")}
	case "fish":
		conf := filepath.Join(u.fishDir(), "conf.d")
		var out []string
		if list, err := fsys.ReadDir(conf); err == nil {
			for _, e := range list {
				if strings.HasSuffix(e.Name(), ".fish") {
					out = append(out, filepath.Join(conf, e.Name()))
				}
			}
		}
		slices.Sort(out)
		return append(out, filepath.Join(u.fishDir(), "config.fish"))
	}
	return nil
}

func (u UserShell) zdot() string {
	if u.ZDotDir != "" {
		return u.ZDotDir
	}
	return u.Home
}

func (u UserShell) fishDir() string {
	if u.ConfigHome != "" {
		return filepath.Join(u.ConfigHome, "fish")
	}
	return filepath.Join(u.Home, ".config", "fish")
}

func (u UserShell) FixFile() string {
	switch u.Name {
	case "zsh":
		return filepath.Join(u.zdot(), ".zshrc")
	case "bash":
		return filepath.Join(u.Home, ".bashrc")
	case "fish":
		return filepath.Join(u.fishDir(), "conf.d", "bento.fish")
	}
	return ""
}

func (u UserShell) fixText() string {
	if u.Name == "fish" {
		return FixLineFish
	}
	return FixLineSh
}

func FindCause(fsys files.FS, u UserShell, prog, argv0 string) Cause {
	c := Cause{Looked: u.Startup(fsys)}
	if strings.Contains(argv0, "/") {
		c.Kind, c.Program = CauseFullPath, expandHome(argv0, u.Home)
		return c
	}
	seen := map[string]bool{}
	var scan func(file string, depth int)
	scan = func(file string, depth int) {
		if seen[file] || depth > 2 {
			return
		}
		seen[file] = true
		data, err := fsys.ReadFile(file)
		if err != nil {
			return
		}
		for i, line := range strings.Split(string(data), "\n") {
			text := strings.TrimSpace(line)
			if text == "" || strings.HasPrefix(text, "#") || strings.Contains(text, "BENTO_TYPED_DIR") {
				continue
			}
			if target, ok := aliasOf(text, prog, u); ok {
				c = Cause{Kind: CauseAlias, File: file, Line: i + 1, Text: text, Program: target, Looked: c.Looked}
				continue
			}
			for _, dir := range prepended(text, u) {
				if executable(fsys, filepath.Join(dir, prog)) {
					c = Cause{Kind: CausePath, File: file, Line: i + 1, Text: text, Dir: dir, Program: filepath.Join(dir, prog), Looked: c.Looked}
					break
				}
			}
			if src, ok := sourced(text, u.Home); ok {
				scan(src, depth+1)
			}
		}
	}
	for _, f := range c.Looked {
		scan(f, 0)
	}
	if c.Kind == CausePath {
		fix := ReadFix(fsys, u)
		c.Fix = &fix
	}
	return c
}

func ReadFix(fsys files.FS, u UserShell) Fix {
	f := Fix{File: u.FixFile(), Text: u.fixText()}
	data, err := fsys.ReadFile(f.File)
	if err != nil {
		f.Line = 1
		return f
	}
	text := string(data)
	for i, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "BENTO_TYPED_DIR") && !strings.HasPrefix(strings.TrimSpace(line), "#") {
			f.Line, f.Present = i+1, true
			return f
		}
	}
	f.Line = lineCount(text) + 1
	return f
}

func AddFix(fsys files.FS, u UserShell) (int, error) {
	f := ReadFix(fsys, u)
	if f.Present {
		return f.Line, nil
	}
	if err := fsys.MkdirAll(filepath.Dir(f.File), 0o755); err != nil {
		return 0, err
	}
	data, err := fsys.ReadFile(f.File)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	add := f.Text + "\n"
	if len(data) > 0 && !strings.HasSuffix(string(data), "\n") {
		add = "\n" + add
	}
	file, err := fsys.OpenFile(f.File, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return 0, err
	}
	if _, err := file.Write([]byte(add)); err != nil {
		file.Close()
		return 0, err
	}
	return f.Line, file.Close()
}

func lineCount(text string) int {
	n := strings.Count(text, "\n")
	if text != "" && !strings.HasSuffix(text, "\n") {
		n++
	}
	return n
}

var (
	aliasSh   = regexp.MustCompile(`^alias\s+(?:-g\s+)?([A-Za-z0-9_.-]+)=(.*)$`)
	aliasFish = regexp.MustCompile(`^alias\s+([A-Za-z0-9_.-]+)(?:=|\s+)(.*)$`)
)

func aliasOf(text, prog string, u UserShell) (string, bool) {
	re := aliasSh
	if u.Name == "fish" {
		re = aliasFish
	}
	m := re.FindStringSubmatch(text)
	if m == nil || m[1] != prog {
		return "", false
	}
	value := strings.Trim(strings.TrimSpace(m[2]), `'"`)
	first, _, _ := strings.Cut(value, " ")
	if !strings.Contains(first, "/") {
		return "", false
	}
	return expandHome(first, u.Home), true
}

var (
	pathAssign = regexp.MustCompile(`(?:^|[\s;])(?:export\s+|typeset\s+(?:-x\s+)?)?PATH=("[^"]*"|'[^']*'|\S+)`)
	zshPath    = regexp.MustCompile(`(?:^|[\s;])path=\(([^)]*)\)`)
	fishSet    = regexp.MustCompile(`^set\s+(?:-[a-zA-Z]+\s+)*(PATH|fish_user_paths)\s+(.*)$`)
	fishAdd    = regexp.MustCompile(`^fish_add_path\s+(.*)$`)
)

func prepended(text string, u UserShell) []string {
	var words []string
	before := func(list []string, old ...string) {
		for _, w := range list {
			if slices.Contains(old, w) {
				break
			}
			words = append(words, w)
		}
	}
	if u.Name == "fish" {
		if m := fishSet.FindStringSubmatch(text); m != nil {
			before(strings.Fields(m[2]), "$PATH", "$fish_user_paths")
		} else if m := fishAdd.FindStringSubmatch(text); m != nil {
			list := strings.Fields(m[1])
			if slices.Contains(list, "-a") || slices.Contains(list, "--append") {
				return nil
			}
			for _, w := range list {
				if !strings.HasPrefix(w, "-") {
					words = append(words, w)
				}
			}
		}
	} else {
		if m := pathAssign.FindStringSubmatch(text); m != nil {
			before(strings.Split(strings.Trim(m[1], `"'`), ":"), "$PATH", "${PATH}")
		}
		if m := zshPath.FindStringSubmatch(text); m != nil {
			before(strings.Fields(m[1]), "$path", "${path[@]}", `"${path[@]}"`, "$PATH")
		}
	}
	var out []string
	for _, w := range words {
		w = expandHome(strings.Trim(w, `"'`), u.Home)
		if filepath.IsAbs(w) {
			out = append(out, filepath.Clean(w))
		}
	}
	return out
}

var sourceLine = regexp.MustCompile(`^(?:\.|source)\s+("[^"]*"|'[^']*'|\S+)\s*$`)

func sourced(text, home string) (string, bool) {
	m := sourceLine.FindStringSubmatch(text)
	if m == nil {
		return "", false
	}
	p := expandHome(strings.Trim(m[1], `"'`), home)
	return p, filepath.IsAbs(p)
}

func expandHome(p, home string) string {
	for _, pre := range []string{"$HOME", "${HOME}", "~"} {
		if p == pre || strings.HasPrefix(p, pre+"/") {
			return home + p[len(pre):]
		}
	}
	return p
}

func executable(fsys files.FS, path string) bool {
	st, err := fsys.Stat(path)
	return err == nil && !st.IsDir() && st.Mode()&0o111 != 0 && st.Mode()&fs.ModeType == 0
}
