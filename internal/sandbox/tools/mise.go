package tools

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type Mise struct {
	Bin   string
	Files files.FS
	Work  string
	Env   []string
	Npm   *NpmRegistry
	Go    *GoProxy
	Run   func(ctx context.Context, bin, dir string, env, args []string) (stdout, stderr []byte, err error)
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
	out, stderr, err := m.Run(ctx, m.Bin, dir, append(m.isolated(dir), extra...), args)
	if err != nil {
		return out, MiseFailed{Args: args, Output: keepEnd(string(stderr)), Err: err}
	}
	return out, nil
}

type MiseFailed struct {
	Args   []string
	Output string
	Err    error
}

func (e MiseFailed) Error() string { return e.Said() }

func (e MiseFailed) Unwrap() error { return e.Err }

func (e MiseFailed) Said() string {
	if by, why := saidBy(said.Why(e.Output)); why != "" {
		return by + " said: " + why
	}
	if how := said.Of(e.Err); strings.HasPrefix(how, "it ") {
		return "mise" + strings.TrimPrefix(how, "it") + " and said nothing."
	} else if how != "" {
		return how
	}
	return "mise said nothing."
}

func saidBy(l string) (program, line string) {
	for _, b := range installSayers {
		if m := b.line.FindStringSubmatch(l); m != nil {
			return b.program, m[1]
		}
	}
	return "mise", l
}

var installSayers = []struct {
	program string
	line    *regexp.Regexp
}{
	{"sh", regexp.MustCompile(`^(?:/bin/)?(?:ba|da)?sh: (?:line )?(?:\d+: )?(.+)$`)},
	{"curl", regexp.MustCompile(`^curl: (.+)$`)},
	{"npm", regexp.MustCompile(`^npm (?:ERR!|error) (.+)$`)},
	{"go", regexp.MustCompile(`^go: (building .+)$`)},
}

func (e MiseFailed) KeptOutput() string { return e.Output }

const maxOutput = 16 << 10

func keepEnd(s string) string {
	if len(s) > maxOutput {
		return s[len(s)-maxOutput:]
	}
	return s
}

var ansiRe = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z]")

func Said(out string, n int) string {
	keep := saidLines(out)
	from := 0
	for i, l := range keep {
		if strings.Contains(l, "mise ERROR") {
			from = i
		}
	}
	return strings.Join(lastOf(keep[from:], n), "\n")
}

func saidLines(out string) []string {
	var keep []string
	for _, l := range strings.Split(ansiRe.ReplaceAllString(out, ""), "\n") {
		l = strings.TrimRight(l, "\r ")
		if i := strings.LastIndex(l, "\r"); i >= 0 {
			l = l[i+1:]
		}
		if strings.TrimSpace(l) == "" || strings.Contains(l, "ERROR Version:") || strings.Contains(l, "Run with --verbose") {
			continue
		}
		keep = append(keep, l)
	}
	return keep
}

func MiseFailure(out string, n int) (why, log string) {
	return said.Why(out), strings.Join(lastOf(saidLines(out), n), "\n")
}

func lastOf(lines []string, n int) []string {
	if len(lines) > n {
		return lines[len(lines)-n:]
	}
	return lines
}

func (m Mise) scratch(what string) (string, error) {
	dir := filepath.Join(m.Work, "runs")
	if err := m.Files.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return m.Files.MkdirTemp(dir, what+"-*")
}

func (m Mise) Versions(ctx context.Context, t Tool) ([]string, error) {
	if IsGo(t.Name) {
		if m.Go == nil {
			return nil, errors.New("no way to read Go's module proxy")
		}
		_, vs, err := m.Go.Module(ctx, GoPackage(t.Name))
		return vs, err
	}
	dir, err := m.scratch("list")
	if err != nil {
		return nil, err
	}
	defer m.Files.RemoveAll(dir)
	out, err := m.run(ctx, dir, nil, "ls-remote", t.miseKey())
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
	if IsGo(t.Name) {
		if m.Go == nil {
			return Locked{}, errors.New("no way to read Go's module proxy")
		}
		gm, err := m.Go.Lock(ctx, GoPackage(t.Name), t.Prefix+version)
		if err != nil {
			return Locked{}, err
		}
		return Locked{GoMod: &gm}, nil
	}
	dir, err := m.scratch("lock")
	if err != nil {
		return Locked{}, err
	}
	defer m.Files.RemoveAll(dir)
	if Templated(t.miseKey()) || Templated(version) {
		return Locked{}, fmt.Errorf("%s %s has {{, {%% or {#, which mise would run as a template", t.Name, version)
	}
	conf := "[tools]\n" + tomlKey(t.miseKey()) + " = " + tomlString(t.Prefix+version) + "\n"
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
	l, graph, err := parseLock(b, t.miseKey(), t.Prefix+version)
	if err != nil || graph == "" {
		return l, err
	}
	manifest, err := m.Files.ReadFile(filepath.Join(dir, filepath.FromSlash(graph), "package.json"))
	if err != nil {
		return Locked{}, fmt.Errorf("mise wrote no dependencies for %s %s: %w", t.Title, version, err)
	}
	deps, err := m.Files.ReadFile(filepath.Join(dir, filepath.FromSlash(graph), "aube-lock.yaml"))
	if err != nil {
		return Locked{}, fmt.Errorf("mise wrote no dependencies for %s %s: %w", t.Title, version, err)
	}
	l.Graph.Manifest, l.Graph.Lock = string(manifest), string(deps)
	if m.Npm != nil {
		facts, err := m.Npm.Facts(ctx, NpmPackage(t.Name, Entry{Backend: l.Backend}), version)
		if err != nil {
			l.Graph.Unread = err.Error()
		}
		l.Graph.Needs, l.Graph.Script = facts.Needs, facts.Script
	}
	return l, nil
}

func parseLock(b []byte, name, version string) (l Locked, graph string, err error) {
	var doc struct {
		Tools map[string][]map[string]any `toml:"tools"`
	}
	if err := toml.Unmarshal(b, &doc); err != nil {
		return Locked{}, "", fmt.Errorf("reading mise's lock: %w", err)
	}
	for _, e := range doc.Tools[name] {
		if v, _ := e["version"].(string); v != version {
			continue
		}
		l := Locked{Files: map[Platform]File{}}
		l.Backend, _ = e["backend"].(string)
		if a, ok := e["aube"].(map[string]any); ok {
			digest, _ := a["digest"].(string)
			graph, _ = a["path"].(string)
			if digest == "" || graph == "" {
				return Locked{}, "", fmt.Errorf("mise's lock has no dependencies for %s %s", name, version)
			}
			l.Graph = &Graph{Digest: digest}
		}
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
		return l, graph, nil
	}
	return Locked{}, "", fmt.Errorf("mise's lock has no %s %s", name, version)
}

func InstallFiles(lock Lock, names []string, p Platform) (conf, lockText []byte, side map[string]string) {
	var c, own, l strings.Builder
	c.WriteString("[tools]\n")
	l.WriteString("lockfile_version = 3\n")
	for _, name := range withGo(lock, withNode(lock, names)) {
		e, ok := lock[name]
		t, known := ToolOf(name, e)
		if !ok || !known || IsGo(name) {
			continue
		}
		if Unwritable(name, e) != "" {
			continue
		}
		v := t.Prefix + e.Version
		key := tomlKey(t.miseKey())
		if e.Own != nil {
			own.WriteString(ownConf(t, e))
		} else {
			fmt.Fprintf(&c, "%s = %s\n", key, tomlString(v))
		}
		fmt.Fprintf(&l, "\n[[tools.%s]]\nversion = %s\n", key, tomlString(v))
		if g := e.Graph; g != nil && FromNpm(name, e) {
			dir := graphDir(name, e.Version)
			fmt.Fprintf(&l, "aube = { path = %s, digest = %s }\n", tomlString(dir), tomlString(g.Digest))
			if side == nil {
				side = map[string]string{}
			}
			side[dir+"/package.json"], side[dir+"/aube-lock.yaml"] = g.Manifest, g.Lock
		}
		if e.Backend != "" {
			fmt.Fprintf(&l, "backend = %s\n", tomlString(backendOf(t, e)))
		}
		if e.Own != nil {
			fmt.Fprintf(&l, "\n[tools.%s.options]\nstrip_components = %s\n", key, tomlString(itoa(e.Own.Strip)))
		}
		if f, ok := e.Files[p]; ok {
			fmt.Fprintf(&l, "\n[tools.%s.%s]\n", key, tomlString("platforms."+string(p)))
			if f.Checksum != "" {
				fmt.Fprintf(&l, "checksum = %s\n", tomlString(f.Checksum))
			}
			fmt.Fprintf(&l, "url = %s\n", tomlString(f.URL))
		}
	}
	for rel, text := range goBuildFiles(lock, names) {
		if side == nil {
			side = map[string]string{}
		}
		side[rel] = text
	}
	return []byte(c.String() + own.String()), []byte(l.String()), side
}

func backendOf(t Tool, e Entry) string {
	if e.Own != nil {
		return t.miseKey()
	}
	return e.Backend
}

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
	if err := CheckWritable(lock, names); err != nil {
		return err
	}
	conf, lk, side := InstallFiles(lock, names, p)
	for rel, text := range side {
		at := filepath.Join(dir, filepath.FromSlash(rel))
		if err := m.Files.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			return err
		}
		if err := m.Files.WriteFile(at, []byte(text), 0o644); err != nil {
			return err
		}
	}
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
	if _, err = m.run(ctx, dir, extra, args...); err != nil {
		return err
	}
	if err := m.linkNpm(ctx, dir, extra, store, lock, names); err != nil {
		return err
	}
	return m.buildGo(ctx, dir, store, lock, names)
}

func (m Mise) linkNpm(ctx context.Context, dir string, extra []string, store string, lock Lock, names []string) error {
	for _, n := range names {
		e, ok := lock[n]
		if !ok || !FromNpm(n, e) {
			continue
		}
		t := NpmTool(n, e)
		out, err := m.run(ctx, dir, extra, "where", t.miseArg(e.Version))
		if err != nil {
			return err
		}
		var target string
		if l := said.Lines(string(out)); len(l) > 0 {
			target = strings.TrimSpace(l[len(l)-1])
		}
		link := t.InstallDir(store, e.Version)
		if err := m.Files.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			return err
		}
		if err := m.Files.RemoveAll(link); err != nil {
			return err
		}
		if err := m.Files.Symlink(target, link); err != nil {
			return fmt.Errorf("linking %s %s: %w", n, e.Version, err)
		}
	}
	return nil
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
	Built                     bool
}

func (d Differ) Error() string {
	if d.Built {
		return fmt.Sprintf("bento's store has %s %s changed since bento built it: nothing was started", GoCommand(d.Tool), d.Version)
	}
	return fmt.Sprintf("space.yml says %s for %s %s, and bento's store has it from %s: nothing was started", d.Want, d.Tool, d.Version, d.Have)
}

func StoreCheck(fsys files.FS, store string, lock Lock, names []string, p Platform) (install []string, differs []Differ) {
	for _, n := range names {
		e, locked := lock[n]
		t, ok := ToolIn(lock, n)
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
		case IsGo(n) && e.GoMod != nil && !builtIntact(fsys, path.Join(t.InstallDir(store, e.Version), GoCommand(n))):
			differs = append(differs, Differ{Tool: n, Version: e.Version, Built: true})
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
		case len(f) == 2 && f[0] == "changed":
			differs = append(differs, Differ{Tool: f[1], Version: lock[f[1]].Version, Built: true})
		case len(f) == 3 && f[0] == "differs":
			e := lock[f[1]]
			differs = append(differs, Differ{Tool: f[1], Version: e.Version, Have: f[2], Want: e.Sum(p)})
		}
	}
	return install, differs
}
