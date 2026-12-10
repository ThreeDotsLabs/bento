package tools

import (
	"archive/zip"
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"path"
	"regexp"
	"strings"
	"sync"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/sumdb"
	"golang.org/x/mod/sumdb/dirhash"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const goPrefix = "go:"

func IsGo(name string) bool {
	pkg, ok := strings.CutPrefix(name, goPrefix)
	if !ok || module.CheckImportPath(pkg) != nil {
		return false
	}
	host, _, _ := strings.Cut(pkg, "/")
	return strings.Contains(host, ".")
}

func GoPackage(name string) string { return strings.TrimPrefix(name, goPrefix) }

func GoCommand(name string) string {
	pkg := GoPackage(name)
	base := path.Base(pkg)
	if _, major, ok := module.SplitPathVersion(pkg); ok && major != "" {
		base = path.Base(strings.TrimSuffix(pkg, major))
	}
	return base
}

type GoMod struct {
	Module string `json:"module"`
	Sum    string `json:"sum"`
	ModSum string `json:"modSum"`
	GoSum  string `json:"goSum,omitempty"`
	Go     string `json:"go,omitempty"`
}

const goLinks = ".bento-go"

func GoTool(name string, e Entry, goVersion string) Tool {
	t := Tool{Name: name, MiseKey: name, Title: GoCommand(name), Prefix: "v", Bins: []string{"."}}
	if e.Version != "" {
		t.Link = path.Join(goLinks, storeName(name)+"@"+e.Version+"-"+goModID(e.GoMod)+"-go"+cmp.Or(goVersion, "none"))
	}
	return t
}

func ToolIn(lock Lock, name string) (Tool, bool) {
	e := lock[name]
	if IsGo(name) && e.Own == nil {
		return GoTool(name, e, lock["go"].Version), true
	}
	return ToolOf(name, e)
}

func goModID(g *GoMod) string {
	if g == nil {
		return "nosum"
	}
	id := kebab(strings.TrimPrefix(g.Sum, "h1:"))
	return id[:min(12, len(id))]
}

func goNeed(name string, g *GoMod) Need {
	n := Need{Command: "go", For: GoCommand(name)}
	if g != nil && g.Go != "" {
		n.Range = ">=" + g.Go
	}
	return n
}

var ErrNotOnProxy = errors.New("not on the module proxy")

const sumGolangOrg = "sum.golang.org+033de0ae+Ac4zctda0e5eza+HJyk9SxEdh+s3Ux18htTTAD8OuAn8"

type GoProxy struct {
	Get               func(ctx context.Context, url string) (io.ReadCloser, error)
	Proxy, SumDB, Key string
}

const maxGoZip = 500 << 20

func (g GoProxy) proxy() string {
	if g.Proxy == "" {
		return "https://proxy.golang.org"
	}
	return g.Proxy
}

func (g GoProxy) read(ctx context.Context, addr string, limit int64) ([]byte, error) {
	if g.Get == nil {
		return nil, errors.New("no way to read Go's module proxy")
	}
	rc, err := g.Get(ctx, addr)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s is over %d MB", addr, limit>>20)
	}
	return b, nil
}

func (g GoProxy) at(mod, file string) (string, error) {
	esc, err := module.EscapePath(mod)
	if err != nil {
		return "", err
	}
	return g.proxy() + "/" + esc + "/@v/" + file, nil
}

func (g GoProxy) Module(ctx context.Context, pkg string) (mod string, versions []string, err error) {
	for p := pkg; p != "." && p != "/" && p != ""; p = path.Dir(p) {
		addr, err := g.at(p, "list")
		if err != nil {
			return "", nil, err
		}
		b, err := g.read(ctx, addr, 4<<20)
		if errors.Is(err, ErrNotOnProxy) {
			continue
		}
		if err != nil {
			return "", nil, err
		}
		vs := strings.Fields(string(b))
		if len(vs) > 0 {
			return p, vs, nil
		}
	}
	return "", nil, fmt.Errorf("no module on %s holds %s, or it is private: %w", hostOf(g.proxy()), pkg, ErrNotOnProxy)
}

func hostOf(addr string) string {
	if h := host(addr); h != "" {
		return h
	}
	return addr
}

func (g GoProxy) Lock(ctx context.Context, pkg, version string) (GoMod, error) {
	mod, _, err := g.Module(ctx, pkg)
	if err != nil {
		return GoMod{}, err
	}
	modAt, err := g.at(mod, version+".mod")
	if err != nil {
		return GoMod{}, err
	}
	modText, err := g.read(ctx, modAt, 16<<20)
	if err != nil {
		return GoMod{}, err
	}
	zipAt, err := g.at(mod, version+".zip")
	if err != nil {
		return GoMod{}, err
	}
	z, err := g.read(ctx, zipAt, maxGoZip)
	if err != nil {
		return GoMod{}, err
	}
	zr, err := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		return GoMod{}, fmt.Errorf("%s %s's zip doesn't read: %w", mod, version, err)
	}
	gm := GoMod{Module: mod}
	if gm.Sum, err = zipHash(zr); err != nil {
		return GoMod{}, err
	}
	if gm.ModSum, err = dirhash.Hash1([]string{"go.mod"}, func(string) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(modText)), nil
	}); err != nil {
		return GoMod{}, err
	}
	top := mod + "@" + version + "/"
	if err := isCommand(zr, top, mod, version, pkg); err != nil {
		return GoMod{}, err
	}
	if f, err := modfile.ParseLax("go.mod", modText, nil); err == nil && f.Go != nil {
		gm.Go = f.Go.Version
	}
	if sum, ok := zipFile(zr, top+"go.sum"); ok {
		gm.GoSum = string(sum)
	}
	db := g.sumdb(ctx)
	want := mod + " " + version + " " + gm.Sum + "\n" + mod + " " + version + "/go.mod " + gm.ModSum + "\n"
	if err := confirm(db, want+gm.GoSum); err != nil {
		return GoMod{}, err
	}
	return gm, nil
}

func zipHash(zr *zip.Reader) (string, error) {
	byName := map[string]*zip.File{}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
		byName[f.Name] = f
	}
	return dirhash.Hash1(names, func(n string) (io.ReadCloser, error) { return byName[n].Open() })
}

func zipFile(zr *zip.Reader, name string) ([]byte, bool) {
	for _, f := range zr.File {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, false
		}
		defer rc.Close()
		b, err := io.ReadAll(io.LimitReader(rc, 16<<20))
		return b, err == nil
	}
	return nil, false
}

func isCommand(zr *zip.Reader, top, mod, version, pkg string) error {
	dir := top
	if rel := strings.TrimPrefix(pkg, mod); rel != "" {
		dir = top + strings.TrimPrefix(rel, "/") + "/"
	}
	found := false
	for _, f := range zr.File {
		rest, ok := strings.CutPrefix(f.Name, dir)
		if !ok || strings.Contains(rest, "/") || !strings.HasSuffix(rest, ".go") || strings.HasSuffix(rest, "_test.go") {
			continue
		}
		found = true
		rc, err := f.Open()
		if err != nil {
			return err
		}
		src, err := io.ReadAll(io.LimitReader(rc, 4<<20))
		rc.Close()
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), rest, src, parser.PackageClauseOnly)
		if err == nil && file.Name.Name == "main" {
			return nil
		}
	}
	if !found {
		return fmt.Errorf("%s %s has no package %s", mod, version, pkg)
	}
	return fmt.Errorf("%s is a library, no command to install", pkg)
}

func confirm(db *sumdb.Client, gosum string) error {
	type want struct{ mod, ver, line string }
	var wants []want
	seen := map[string]bool{}
	sc := bufio.NewScanner(strings.NewReader(gosum))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 3 {
			continue
		}
		line := strings.Join(f, " ")
		if seen[line] {
			continue
		}
		seen[line] = true
		wants = append(wants, want{f[0], f[1], line})
	}
	errs := make([]error, len(wants))
	var wg sync.WaitGroup
	limit := make(chan struct{}, 8)
	for i, w := range wants {
		wg.Add(1)
		crash.Go("checking a Go module's sum in Go's checksum database", func() {
			defer wg.Done()
			limit <- struct{}{}
			defer func() { <-limit }()
			lines, err := db.Lookup(w.mod, w.ver)
			if err != nil {
				errs[i] = fmt.Errorf("Go's checksum database has no %s %s: %w", w.mod, w.ver, err)
				return
			}
			for _, l := range lines {
				if l == w.line {
					return
				}
			}
			errs[i] = fmt.Errorf("%s: Go's checksum database says %s", w.line, strings.Join(lines, "; "))
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

func (g GoProxy) sumdb(ctx context.Context) *sumdb.Client {
	return sumdb.NewClient(&sumOps{ctx: ctx, g: g, config: map[string][]byte{}, cache: map[string][]byte{}})
}

type sumOps struct {
	ctx    context.Context
	g      GoProxy
	mu     sync.Mutex
	config map[string][]byte
	cache  map[string][]byte
}

func (o *sumOps) ReadRemote(p string) ([]byte, error) {
	base := o.g.SumDB
	if base == "" {
		base = "https://sum.golang.org"
	}
	return o.g.read(o.ctx, base+p, 64<<20)
}

func (o *sumOps) ReadConfig(file string) ([]byte, error) {
	if file == "key" {
		if o.g.Key != "" {
			return []byte(o.g.Key), nil
		}
		return []byte(sumGolangOrg), nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.config[file], nil
}

func (o *sumOps) WriteConfig(file string, old, new []byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !bytes.Equal(o.config[file], old) {
		return sumdb.ErrWriteConflict
	}
	o.config[file] = new
	return nil
}

func (o *sumOps) ReadCache(file string) ([]byte, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if b, ok := o.cache[file]; ok {
		return b, nil
	}
	return nil, errors.New("not cached")
}

func (o *sumOps) WriteCache(file string, data []byte) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.cache[file] = data
}

func (o *sumOps) Log(string) {}

func (o *sumOps) SecurityError(msg string) {}

var (
	goSumRe     = regexp.MustCompile(`^h1:[A-Za-z0-9+/]{43}=$`)
	goVersionRe = regexp.MustCompile(`^1(\.[0-9]+){1,2}([a-z]+[0-9]+)?$`)
)

func CheckGoMod(name string, e Entry) error {
	g := e.GoMod
	if g == nil || g.Module == "" {
		return errors.New("no module: nothing of it is built")
	}
	if module.CheckPath(g.Module) != nil {
		return fmt.Errorf("its module %q isn't a module's path", g.Module)
	}
	if pkg := GoPackage(name); pkg != g.Module && !strings.HasPrefix(pkg, g.Module+"/") {
		return fmt.Errorf("%s isn't in its module %s", pkg, g.Module)
	}
	if module.Check(g.Module, "v"+strings.TrimPrefix(e.Version, "v")) != nil {
		return fmt.Errorf("its version %q isn't one of its module's", e.Version)
	}
	if !goSumRe.MatchString(g.Sum) {
		return errors.New("its sum isn't Go's checksum database's (h1:): nothing of it is built")
	}
	if !goSumRe.MatchString(g.ModSum) {
		return errors.New("its go.mod's sum isn't Go's checksum database's (h1:): nothing of it is built")
	}
	if g.Go != "" && !goVersionRe.MatchString(g.Go) {
		return fmt.Errorf("the Go its module asks for, %q, isn't a Go version", g.Go)
	}
	for _, l := range strings.Split(g.GoSum, "\n") {
		if l == "" {
			continue
		}
		f := strings.Split(l, " ")
		if len(f) != 3 || module.CheckPath(f[0]) != nil || module.Check(f[0], strings.TrimSuffix(f[1], "/go.mod")) != nil || !goSumRe.MatchString(f[2]) {
			return fmt.Errorf("a line of its go.sum isn't a sum: %q", l)
		}
	}
	return nil
}
