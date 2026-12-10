package tools

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

func (t Tool) InstallRel(version string) string {
	if t.Link != "" {
		return t.Link
	}
	return path.Join("installs", t.Name, t.Prefix+version)
}

func (ls *Locks) Kept() map[string]bool {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	keep := map[string]bool{}
	for _, l := range ls.spaces {
		for name, e := range l {
			if t, ok := ToolIn(l, name); ok && e.Version != "" {
				keep[t.InstallRel(e.Version)] = true
			}
		}
	}
	return keep
}

func Installed(fsys files.FS, store string) []string {
	var out []string
	for _, t := range Catalogue {
		entries, err := fsys.ReadDir(filepath.Join(store, "installs", t.Name))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() && e.Type()&os.ModeSymlink == 0 {
				out = append(out, path.Join("installs", t.Name, e.Name()))
			}
		}
	}
	return out
}

const ContainerInstalled = `cd ` + StoreDir + ` 2>/dev/null || exit 0
for d in installs/*/*; do [ -d "$d" ] && [ ! -L "$d" ] && echo "$d"; done
exit 0`

func ParseInstalled(out string) []string {
	var dirs []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			dirs = append(dirs, l)
		}
	}
	return dirs
}

func Unused(installed []string, keep map[string]bool) []string {
	var out []string
	for _, d := range installed {
		if keep[d] || !installRel.MatchString(d) {
			continue
		}
		parts := strings.Split(d, "/")
		if _, ok := Find(parts[1]); !ok && !strings.HasPrefix(parts[1], "http-") {
			continue
		}
		out = append(out, d)
	}
	slices.Sort(out)
	return out
}

var installRel = regexp.MustCompile(`^installs/[a-z0-9-]+/[A-Za-z0-9][A-Za-z0-9._+-]*$`)

func RemoveInstalls(fsys files.FS, store string, rels []string) error {
	for _, rel := range rels {
		if !installRel.MatchString(rel) || strings.Contains(rel, "..") {
			return fmt.Errorf("not an install folder: %q", rel)
		}
		if err := fsys.RemoveAll(filepath.Join(store, filepath.FromSlash(rel))); err != nil {
			return err
		}
	}
	return nil
}

func ContainerRemove(rels []string) (string, error) {
	var b strings.Builder
	for _, rel := range rels {
		if !installRel.MatchString(rel) || strings.Contains(rel, "..") {
			return "", fmt.Errorf("not an install folder: %q", rel)
		}
		fmt.Fprintf(&b, "rm -rf -- '%s'\n", path.Join(StoreDir, rel))
	}
	return b.String(), nil
}
