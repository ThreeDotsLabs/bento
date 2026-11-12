package spaceconfig

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

const (
	composeTable    = "compose"
	composeProfiles = "compose.profiles"
	composeHidden   = "hidden"
)

type Compose struct {
	Hidden   []string
	Profiles map[string][]string
}

type fileCompose struct {
	Hidden   []string            `toml:"hidden"`
	Profiles map[string][]string `toml:"profiles"`
}

func checkCompose(rel string, b []byte, f fileCompose) error {
	for _, p := range f.Hidden {
		if _, err := hiddenGlob(p); err != nil {
			return &FileError{Path: rel, Line: lineOf(b, composeHidden), Msg: fmt.Sprintf("compose hidden pattern %q: %s", p, err)}
		}
	}
	for file, profiles := range f.Profiles {
		for _, p := range profiles {
			if !validProfile(p) {
				return &FileError{Path: rel, Line: lineOf(b, quote(file)), Msg: fmt.Sprintf("compose profile %q of %s: a profile is letters, digits, _ . -", p, file)}
			}
		}
	}
	return nil
}

func hiddenGlob(pattern string) (review.Glob, error) {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || strings.HasPrefix(pattern, "!") {
		return review.Glob{}, errors.New("a pattern is a path from the worktree's root, with * and **")
	}
	g, err := review.ParseGlob("/" + strings.TrimPrefix(pattern, "/"))
	if inner := errors.Unwrap(err); inner != nil {
		err = inner
	}
	return g, err
}

func (c Compose) HiddenBy(file string) (string, bool) {
	for _, p := range c.Hidden {
		if g, err := hiddenGlob(p); err == nil && g.Match(file) {
			return p, true
		}
	}
	return "", false
}

func validProfile(p string) bool {
	if p == "" {
		return false
	}
	for i, r := range p {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
		if !letter && (i == 0 || !strings.ContainsRune("_.-", r)) {
			return false
		}
	}
	return true
}

func (c *Compose) merge(f fileCompose) {
	for _, p := range f.Hidden {
		if !slices.Contains(c.Hidden, p) {
			c.Hidden = append(c.Hidden, p)
		}
	}
	for file, profiles := range f.Profiles {
		if c.Profiles == nil {
			c.Profiles = map[string][]string{}
		}
		c.Profiles[file] = slices.Clone(profiles)
	}
}

func SetComposeProfiles(fsys files.FS, root, file string, profiles []string) error {
	file = filepath.ToSlash(strings.TrimSpace(file))
	if file == "" {
		return errors.New("no compose file")
	}
	profiles = slices.Clone(profiles)
	slices.Sort(profiles)
	profiles = slices.Compact(profiles)
	for _, p := range profiles {
		if !validProfile(p) {
			return fmt.Errorf("%q can't be a profile: use letters, digits, _ . -", p)
		}
	}
	if st, err := fsys.Stat(root); err != nil || !st.IsDir() {
		return &FileError{Path: root, Msg: "repository directory not found"}
	}
	if err := editComposeProfiles(fsys, root, SharedFile, file, profiles); err != nil {
		return err
	}
	return editComposeProfiles(fsys, root, LocalFile, file, nil)
}

func editComposeProfiles(fsys files.FS, root, name, file string, profiles []string) error {
	rel := filepath.Join(Dir, name)
	path := filepath.Join(root, rel)
	b, err := fsys.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return &FileError{Path: rel, Msg: err.Error()}
	}
	exists := err == nil
	if _, err := readDoc(fsys, root, name); err != nil {
		return err
	}
	value := ""
	if len(profiles) > 0 {
		q := make([]string, len(profiles))
		for i, p := range profiles {
			q[i] = quote(p)
		}
		value = "[" + strings.Join(q, ", ") + "]"
	}
	src := string(b)
	out := setLine(src, composeProfiles, quote(file), value)
	if value == "" {
		out = dropEmptyTable(out, composeProfiles)
	}
	if out == src || !exists && strings.TrimSpace(out) == "" {
		return nil
	}
	var check fileDoc
	if err := toml.NewDecoder(strings.NewReader(out)).DisallowUnknownFields().Decode(&check); err != nil {
		return &FileError{Path: rel, Msg: fmt.Sprintf("can't edit this file automatically (%s)", strings.TrimPrefix(err.Error(), "toml: "))}
	}
	if got := check.Compose.Profiles[file]; !slices.Equal(got, profiles) {
		return &FileError{Path: rel, Msg: "can't edit the [compose.profiles] table automatically; keep its lines in the form \"file\" = [\"profile\"]"}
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

func SetComposeHidden(fsys files.FS, root, file string, hidden bool) error {
	file = filepath.ToSlash(strings.TrimSpace(file))
	if file == "" {
		return errors.New("no compose file")
	}
	if st, err := fsys.Stat(root); err != nil || !st.IsDir() {
		return &FileError{Path: root, Msg: "repository directory not found"}
	}
	if err := editComposeHidden(fsys, root, SharedFile, file, hidden); err != nil {
		return err
	}
	if hidden {
		return nil
	}
	return editComposeHidden(fsys, root, LocalFile, file, false)
}

func editComposeHidden(fsys files.FS, root, name, file string, hidden bool) error {
	rel := filepath.Join(Dir, name)
	path := filepath.Join(root, rel)
	b, err := fsys.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return &FileError{Path: rel, Msg: err.Error()}
	}
	exists := err == nil
	doc, err := readDoc(fsys, root, name)
	if err != nil {
		return err
	}
	patterns := slices.Clone(doc.Compose.Hidden)
	if hidden {
		if slices.Contains(patterns, file) {
			return nil
		}
		patterns = append(patterns, file)
	} else {
		patterns = slices.DeleteFunc(patterns, func(p string) bool { return strings.TrimPrefix(p, "/") == file })
	}
	value := ""
	if len(patterns) > 0 {
		q := make([]string, len(patterns))
		for i, p := range patterns {
			q[i] = quote(p)
		}
		value = "[" + strings.Join(q, ", ") + "]"
	}
	src := string(b)
	out := src
	if lines := splitLines(src); value != "" && !hasSection(lines, composeTable) {
		if at, _ := section(lines, composeProfiles); at >= 0 {
			lines = slices.Insert(lines, at, "["+composeTable+"]", composeHidden+" = "+value, "")
			out = strings.Join(lines, "\n")
		}
	}
	if out == src {
		out = setLine(src, composeTable, composeHidden, value)
	}
	if value == "" {
		out = dropEmptyTable(out, composeTable)
	}
	if out == src || !exists && strings.TrimSpace(out) == "" {
		return nil
	}
	var check fileDoc
	if err := toml.NewDecoder(strings.NewReader(out)).DisallowUnknownFields().Decode(&check); err != nil {
		return &FileError{Path: rel, Msg: fmt.Sprintf("can't edit this file automatically (%s)", strings.TrimPrefix(err.Error(), "toml: "))}
	}
	if !slices.Equal(check.Compose.Hidden, patterns) {
		return &FileError{Path: rel, Msg: "can't edit the [compose] table automatically; keep its hidden line in the form hidden = [\"file\"]"}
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

func hasSection(lines []string, table string) bool {
	start, _ := section(lines, table)
	return start >= 0
}

func dropEmptyTable(src, table string) string {
	lines := splitLines(src)
	start, end := section(lines, table)
	if start < 0 {
		return src
	}
	for _, l := range lines[start+1 : end] {
		if strings.TrimSpace(l) != "" {
			return src
		}
	}
	from := start
	for from > 0 && strings.TrimSpace(lines[from-1]) == "" {
		from--
	}
	rest := lines[end:]
	if from > 0 && len(rest) > 0 {
		rest = append([]string{""}, rest...)
	}
	out := strings.Join(append(slices.Clone(lines[:from]), rest...), "\n")
	if from > 0 && len(lines[end:]) == 0 {
		out += "\n"
	}
	if strings.TrimSpace(out) == "" {
		return ""
	}
	return out
}
