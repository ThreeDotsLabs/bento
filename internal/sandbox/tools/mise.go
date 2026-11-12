package tools

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Mise struct {
	Bin   string
	Files files.FS
	Work  string
	Env   []string
}

var _ Source = Mise{}

func (m Mise) isolated(dir string) []string {
	home, _ := m.Files.UserHomeDir()
	return []string{
		"HOME=" + home,
		"PATH=/usr/bin:/bin:/usr/sbin:/sbin",
		"MISE_CONFIG_DIR=" + filepath.Join(m.Work, "config"),
		"MISE_GLOBAL_CONFIG_FILE=" + filepath.Join(m.Work, "config", "config.toml"),
		"MISE_DATA_DIR=" + filepath.Join(m.Work, "data"),
		"MISE_CACHE_DIR=" + filepath.Join(m.Work, "cache"),
		"MISE_STATE_DIR=" + filepath.Join(m.Work, "state"),
		"MISE_TRUSTED_CONFIG_PATHS=" + dir,
		"MISE_YES=1",
		"MISE_OVERRIDE_TOOL_VERSIONS_FILENAMES=none",
		"MISE_IDIOMATIC_VERSION_FILE_ENABLE_TOOLS=",
		"MISE_DISABLE_BACKENDS=asdf,vfox",
	}
}

func (m Mise) run(ctx context.Context, dir string, extra []string, args ...string) ([]byte, error) {
	if err := m.Files.MkdirAll(filepath.Join(m.Work, "config"), 0o755); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, m.Bin, args...)
	cmd.Dir = dir
	cmd.Env = append(m.isolated(dir), extra...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return out, fmt.Errorf("mise %s: %s", args[0], Said(msg, 4))
		}
		return out, fmt.Errorf("mise %s: %w", args[0], err)
	}
	return out, nil
}

var ansiRe = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z]")

func Said(out string, n int) string {
	var keep []string
	from := 0
	for _, l := range strings.Split(ansiRe.ReplaceAllString(out, ""), "\n") {
		l = strings.TrimRight(l, "\r ")
		if i := strings.LastIndex(l, "\r"); i >= 0 {
			l = l[i+1:]
		}
		if strings.TrimSpace(l) == "" || strings.Contains(l, "ERROR Version:") || strings.Contains(l, "Run with --verbose") {
			continue
		}
		if strings.Contains(l, "mise ERROR") {
			from = len(keep)
		}
		keep = append(keep, l)
	}
	return lastLines(strings.Join(keep[from:], "\n"), n)
}

func lastLines(s string, n int) string {
	l := strings.Split(s, "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}

func (m Mise) scratch(what string) (string, error) {
	dir := filepath.Join(m.Work, "runs")
	if err := m.Files.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return m.Files.MkdirTemp(dir, what+"-*")
}

func (m Mise) Versions(ctx context.Context, t Tool) ([]string, error) {
	dir, err := m.scratch("list")
	if err != nil {
		return nil, err
	}
	defer m.Files.RemoveAll(dir)
	out, err := m.run(ctx, dir, nil, "ls-remote", t.Name)
	if err != nil {
		return nil, err
	}
	var vs []string
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			vs = append(vs, l)
		}
	}
	return vs, nil
}

func (m Mise) Registry(ctx context.Context) ([]byte, error) {
	dir, err := m.scratch("registry")
	if err != nil {
		return nil, err
	}
	defer m.Files.RemoveAll(dir)
	return m.run(ctx, dir, []string{"MISE_DISABLE_BACKENDS="}, "registry", "--json", "--hide-aliased")
}

func (m Mise) Lock(ctx context.Context, t Tool, version string) (Locked, error) {
	dir, err := m.scratch("lock")
	if err != nil {
		return Locked{}, err
	}
	defer m.Files.RemoveAll(dir)
	conf := fmt.Sprintf("[tools]\n%s = %q\n", t.Name, t.Prefix+version)
	if err := m.Files.WriteFile(filepath.Join(dir, "mise.toml"), []byte(conf), 0o644); err != nil {
		return Locked{}, err
	}
	var ps []string
	for _, p := range Platforms {
		ps = append(ps, string(p))
	}
	if _, err := m.run(ctx, dir, nil, "lock", "--platform", strings.Join(ps, ",")); err != nil {
		return Locked{}, err
	}
	b, err := m.Files.ReadFile(filepath.Join(dir, "mise.lock"))
	if err != nil {
		return Locked{}, fmt.Errorf("mise wrote no lock for %s %s: %w", t.Title, version, err)
	}
	return parseLock(b, t.Name, t.Prefix+version)
}

func parseLock(b []byte, name, version string) (Locked, error) {
	var doc struct {
		Tools map[string][]map[string]any `toml:"tools"`
	}
	if err := toml.Unmarshal(b, &doc); err != nil {
		return Locked{}, fmt.Errorf("reading mise's lock: %w", err)
	}
	for _, e := range doc.Tools[name] {
		if v, _ := e["version"].(string); v != version {
			continue
		}
		l := Locked{Files: map[Platform]File{}}
		l.Backend, _ = e["backend"].(string)
		for k, v := range e {
			p, ok := strings.CutPrefix(k, "platforms.")
			tbl, isTable := v.(map[string]any)
			if !ok || !isTable {
				continue
			}
			f := File{}
			f.URL, _ = tbl["url"].(string)
			f.Checksum, _ = tbl["checksum"].(string)
			l.Files[Platform(p)] = f
		}
		return l, nil
	}
	return Locked{}, fmt.Errorf("mise's lock has no %s %s", name, version)
}

func InstallFiles(lock Lock, names []string, p Platform) (conf, lockText []byte) {
	var c, own, l strings.Builder
	c.WriteString("[tools]\n")
	l.WriteString("lockfile_version = 3\n")
	for _, name := range names {
		e, ok := lock[name]
		t, known := ToolOf(name, e)
		if !ok || !known {
			continue
		}
		v := t.Prefix + e.Version
		key := quoteKey(t.miseKey())
		if e.Own != nil {
			own.WriteString(ownConf(t, e))
		} else {
			fmt.Fprintf(&c, "%s = %q\n", key, v)
		}
		fmt.Fprintf(&l, "\n[[tools.%s]]\nversion = %q\n", key, v)
		if e.Backend != "" {
			fmt.Fprintf(&l, "backend = %q\n", backendOf(t, e))
		}
		if e.Own != nil {
			fmt.Fprintf(&l, "\n[tools.%s.options]\nstrip_components = %q\n", key, itoa(e.Own.Strip))
		}
		if f, ok := e.Files[p]; ok {
			fmt.Fprintf(&l, "\n[tools.%s.%q]\n", key, "platforms."+string(p))
			if f.Checksum != "" {
				fmt.Fprintf(&l, "checksum = %q\n", f.Checksum)
			}
			fmt.Fprintf(&l, "url = %q\n", f.URL)
		}
	}
	return []byte(c.String() + own.String()), []byte(l.String())
}

func backendOf(t Tool, e Entry) string {
	if e.Own != nil {
		return t.miseKey()
	}
	return e.Backend
}

func quoteKey(k string) string {
	for _, r := range k {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return quote(k)
		}
	}
	return k
}

func quote(s string) string { return strconv.Quote(s) }

func itoa(n int) string { return strconv.Itoa(n) }

func installEnvOf(store string, names []string) []string {
	var env []string
	for _, n := range names {
		if t, ok := Find(n); ok {
			env = append(env, t.installEnv(store)...)
		}
	}
	return env
}

func (m Mise) Install(ctx context.Context, store string, lock Lock, names []string, p Platform) error {
	dir, err := m.scratch("install")
	if err != nil {
		return err
	}
	defer m.Files.RemoveAll(dir)
	conf, lk := InstallFiles(lock, names, p)
	if err := m.Files.WriteFile(filepath.Join(dir, "mise.toml"), conf, 0o644); err != nil {
		return err
	}
	if err := m.Files.WriteFile(filepath.Join(dir, "mise.lock"), lk, 0o644); err != nil {
		return err
	}
	if err := m.Files.MkdirAll(store, 0o755); err != nil {
		return err
	}
	extra := append([]string{"MISE_DATA_DIR=" + store}, installEnvOf(store, names)...)
	extra = append(extra, m.Env...)
	args := []string{"install", "--locked"}
	for _, d := range installDirs(store, lock, names) {
		if st, err := m.Files.Stat(d); err == nil && st.IsDir() {
			args = append(args, "--force")
			break
		}
	}
	_, err = m.run(ctx, dir, extra, args...)
	return err
}

func WriteSums(fsys files.FS, store string, lock Lock, names []string, p Platform) error {
	if err := fsys.MkdirAll(store+"/"+sumsDir, 0o755); err != nil {
		return err
	}
	for _, n := range names {
		e, ok := lock[n]
		if !ok {
			continue
		}
		path := SumFile(store, n, e.Version)
		if err := fsys.WriteFile(path+".part", []byte(e.Sum(p)), 0o644); err != nil {
			return err
		}
		if err := fsys.Rename(path+".part", path); err != nil {
			return err
		}
	}
	return nil
}

type Differ struct {
	Tool, Version, Have, Want string
}

func (d Differ) Error() string {
	return fmt.Sprintf("space.yml says %s for %s %s, and bento's store has it from %s: nothing was started", d.Want, d.Tool, d.Version, d.Have)
}

func StoreCheck(fsys files.FS, store string, lock Lock, names []string, p Platform) (install []string, differs []Differ) {
	for _, n := range names {
		e, locked := lock[n]
		t, ok := ToolOf(n, e)
		if !ok || !locked {
			continue
		}
		if st, err := fsys.Stat(t.InstallDir(store, e.Version)); err != nil || !st.IsDir() {
			install = append(install, n)
			continue
		}
		b, err := fsys.ReadFile(SumFile(store, n, e.Version))
		switch {
		case err != nil:
			install = append(install, n)
		case string(b) != e.Sum(p):
			differs = append(differs, Differ{Tool: n, Version: e.Version, Have: string(b), Want: e.Sum(p)})
		}
	}
	return install, differs
}

func ParseProbe(out string, lock Lock, p Platform) (install []string, differs []Differ) {
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		switch {
		case len(f) == 1:
			install = append(install, f[0])
		case len(f) == 2 && f[0] == "unverified":
			install = append(install, f[1])
		case len(f) == 3 && f[0] == "differs":
			e := lock[f[1]]
			differs = append(differs, Differ{Tool: f[1], Version: e.Version, Have: f[2], Want: e.Sum(p)})
		}
	}
	return install, differs
}
