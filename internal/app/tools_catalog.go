package app

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ulikunitz/xz"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/catalog"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/provenance"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/release"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/sigstore"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/toolread"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type toolsCatalog struct {
	mu                  sync.Mutex
	reads               map[string]*catRead
	searched, searching string
	found               toolread.ToolSearch
	registry            []catalog.RegistryTool
	debian              *catalog.DebianIndex
}

type catRead struct {
	done bool
	at   time.Time
	val  any
	err  string
	wait core.StepWait
}

func (a *App) catDoing(key string, w core.StepWait) {
	c := &a.sbx.cat
	c.mu.Lock()
	if r, ok := c.reads[key]; ok {
		r.wait = w
	}
	c.mu.Unlock()
	a.post(func() {})
}

func (a *App) catWait(key string) core.StepWait {
	c := &a.sbx.cat
	c.mu.Lock()
	defer c.mu.Unlock()
	if r, ok := c.reads[key]; ok && !r.done {
		return r.wait
	}
	return core.StepWait{}
}

const catTTL = 10 * time.Minute

func (a *App) catRead(key string, ttl time.Duration, fn func(ctx context.Context) (any, error)) (any, bool, string) {
	c := &a.sbx.cat
	c.mu.Lock()
	if c.reads == nil {
		c.reads = map[string]*catRead{}
	}
	r, ok := c.reads[key]
	if ok && (!r.done || a.now().Sub(r.at) < ttl) {
		val, pending, err := r.val, !r.done, r.err
		c.mu.Unlock()
		return val, pending, err
	}
	r = &catRead{}
	c.reads[key] = r
	c.mu.Unlock()
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		v, err := fn(ctx)
		c.mu.Lock()
		r.done, r.at, r.val = true, a.now(), v
		if err != nil {
			r.err = err.Error()
		}
		c.mu.Unlock()
		a.post(func() {})
	})
	return nil, true, ""
}

func (a *App) catKnown(key string, ttl time.Duration) bool {
	c := &a.sbx.cat
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.reads[key]
	return ok && (!r.done || a.now().Sub(r.at) < ttl)
}

func (a *App) lookup() provenance.Lookup {
	h := provenance.HTTP{Client: &http.Client{Timeout: 30 * time.Second}, GitHubToken: a.currentToken()}
	return provenance.Lookup{Get: h, Hop: h, Verify: sigstore.PublicGood()}
}

func (a *App) recipes() catalog.Recipes {
	return catalog.Recipes{Fetch: catalog.HTTPS{Client: &http.Client{Timeout: 30 * time.Second}, Retries: 2, Wait: time.Second},
		Cache: catalog.Cache{Files: a.Files, Dir: filepath.Join(a.sandboxCache(), "catalog", "aqua")}, Base: catalog.AquaBase, Commit: catalog.AquaCommit}
}

func (a *App) debianIndex(ctx context.Context, snap catalog.Snapshot) (*catalog.DebianIndex, error) {
	c := &a.sbx.cat
	c.mu.Lock()
	ix := c.debian
	c.mu.Unlock()
	if ix != nil && ix.Snapshot == snap {
		return ix, nil
	}
	return once(&a.sbx.flight, "debian:"+snap.String(), func() (*catalog.DebianIndex, error) {
		keys, err := catalog.DebianKeys()
		if err != nil {
			return nil, err
		}
		d := catalog.Debian{Fetch: catalog.HTTPS{Client: &http.Client{Timeout: 2 * time.Minute}, Retries: 3, Wait: 2 * time.Second},
			Cache: catalog.Cache{Files: a.Files, Dir: filepath.Join(a.sandboxCache(), "catalog", "debian")}, Keys: keys}
		ix, err := d.Load(ctx, snap, []tools.Platform{tools.LinuxArm64, tools.LinuxX64})
		if err != nil {
			return nil, err
		}
		c.mu.Lock()
		c.debian = ix
		c.mu.Unlock()
		return ix, nil
	})
}

func (a *App) SearchTools(q string) toolread.ToolSearch {
	c := &a.sbx.cat
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.found
	if c.searched == q {
		return out
	}
	out.Pending = true
	if c.searching == q {
		return out
	}
	c.searching = q
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		cat, err := a.catalogueFor(ctx)
		var notes [4]string
		if err != nil {
			notes[1] = err.Error()
		}
		groups := cat.Search(ctx, q)
		for i := range groups {
			if notes[i] != "" {
				groups[i].Note = notes[i]
			}
		}
		c.mu.Lock()
		if c.searching == q {
			c.searched, c.found = q, toolread.ToolSearch{Query: q, Groups: groups}
		}
		c.mu.Unlock()
		a.post(func() {})
	})
	return out
}

func toolFor(name string) tools.Tool {
	if t, ok := tools.Find(name); ok {
		return t
	}
	if tools.IsNpm(name) {
		return tools.NpmTool(name, tools.Entry{})
	}
	if tools.IsGo(name) {
		return tools.GoTool(name, tools.Entry{}, "")
	}
	return tools.RegistryTool(name)
}

func (a *App) ResolveTool(name, backend, spec string) toolread.ToolResolve {
	v, pending, err := a.catRead("resolve\x00"+name+"\x00"+backend+"\x00"+spec, catTTL, func(ctx context.Context) (any, error) {
		fr, err := a.freezer().Freeze(ctx, FreezeRequest{Name: name, Spec: spec, Backend: backend})
		if err != nil {
			return nil, err
		}
		ft := fr.Tool
		ft.For = spec
		return ft, nil
	})
	ft, _ := v.(core.FrozenTool)
	return toolread.ToolResolve{Pending: pending, Err: err, Frozen: ft}
}

func (a *App) FreezePackages(names []string) toolread.PackagesFreeze {
	v, pending, err := a.catRead("packages\x00"+strings.Join(names, " "), catTTL, func(ctx context.Context) (any, error) {
		c, err := a.catalogueFor(ctx)
		if err != nil {
			return nil, err
		}
		ix := c.Debian
		if ix == nil {
			return nil, errors.New("Debian's index isn't read: try again in a moment")
		}
		snap := ix.Snapshot
		fp := &core.FrozenPackages{Snapshot: snap.String(), Packages: map[string]core.FrozenPackage{}}
		for _, n := range names {
			p, err := ix.Lookup(n)
			if err != nil {
				return nil, err
			}
			version, _ := p.Version()
			sums := map[string]string{}
			for pl, f := range p.Files {
				sums[f.Arch(pl)] = f.SHA256
			}
			fp.Packages[n] = core.FrozenPackage{Version: version, SHA256: sums}
		}
		return fp, nil
	})
	fp, _ := v.(*core.FrozenPackages)
	return toolread.PackagesFreeze{Pending: pending, Err: err, Frozen: fp}
}

func (a *App) ToolVersions(name, backend string) toolread.VersionsRead {
	v, pending, err := a.catRead("versions\x00"+name, time.Hour, func(ctx context.Context) (any, error) {
		src, err := a.toolSource(ctx)
		if err != nil {
			return nil, err
		}
		return src.Versions(ctx, toolFor(name))
	})
	listed, _ := v.([]string)
	return toolread.VersionsRead{Pending: pending, Err: err, Listed: listed}
}

func (a *App) ToolSource(name string, ft core.FrozenTool) toolread.SourceRead {
	b, _ := json.Marshal(ft)
	v, pending, err := a.catRead("source\x00"+name+"\x00"+string(b), catTTL, func(ctx context.Context) (any, error) {
		l := a.lookup()
		sr := toolread.SourceRead{Sources: map[tools.Platform]provenance.Source{}}
		if pkg, ok := strings.CutPrefix(ft.Backend, "aqua:"); ok && ft.Own == nil {
			if p, err := a.recipes().Proof(ctx, pkg); err == nil {
				sr.Recipe = &p
			}
		}
		for _, p := range tools.Platforms {
			f, ok := ft.Files[string(p)]
			if !ok {
				continue
			}
			s, err := sourceOf(ctx, l, f.URL, nil)
			if err != nil {
				return nil, fmt.Errorf("%s's file: %w", p, err)
			}
			sr.Sources[p] = againstFrozen(s, f.Checksum)
		}
		return sr, nil
	})
	sr, _ := v.(toolread.SourceRead)
	sr.Pending, sr.Err = pending, err
	return sr
}

func sourceOf(ctx context.Context, l provenance.Lookup, u string, file *provenance.Content) (provenance.Source, error) {
	if rf, ok := releaseFile(u); ok {
		nf := provenance.NPMFile{Package: rf.Repo, Version: strings.TrimPrefix(rf.Tag, "v"), Path: "bin/" + rf.Asset}
		if s, err := l.NPMBacked(ctx, rf, nf, file); err == nil {
			return s, nil
		}
	}
	return l.Address(ctx, u, file)
}

func releaseFile(u string) (provenance.ReleaseFile, bool) {
	rest, ok := strings.CutPrefix(u, "https://github.com/")
	if !ok {
		return provenance.ReleaseFile{}, false
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 6 || parts[2] != "releases" || parts[3] != "download" {
		return provenance.ReleaseFile{}, false
	}
	return provenance.ReleaseFile{Owner: parts[0], Repo: parts[1], Tag: parts[4], Asset: parts[5]}, true
}

func againstFrozen(s provenance.Source, checksum string) provenance.Source {
	sum := strings.TrimPrefix(checksum, "sha256:")
	s.Hash.SHA256 = sum
	for i := range s.Hash.Agrees {
		s.Hash.Agrees[i].Matches = strings.EqualFold(s.Hash.Agrees[i].Value, sum)
	}
	return s
}

func (a *App) PackageSource(name, snapshot string, fp core.FrozenPackage) toolread.SourceRead {
	v, pending, err := a.catRead("package-source\x00"+snapshot+"\x00"+name, catTTL, func(ctx context.Context) (any, error) {
		snap, err := catalog.ParseSnapshot(snapshot)
		if err != nil {
			return nil, err
		}
		ix, err := a.debianIndex(ctx, snap)
		if err != nil {
			return nil, err
		}
		p, err := ix.Lookup(name)
		if err != nil {
			return nil, err
		}
		sr := toolread.SourceRead{Sources: map[tools.Platform]provenance.Source{}}
		for pl, f := range p.Files {
			arch := f.Arch(pl)
			s, err := provenance.Debian(provenance.DebianPackage{Name: name, Version: f.Version, Arch: arch, Maintainer: p.Maintainer, Suite: f.Suite,
				Filename: strings.TrimPrefix(f.URL, debPool(f.URL)), Size: f.Size, SHA256: f.SHA256, Snapshot: snapshotTime(snapshot), IndexChecked: true}, nil)
			if err != nil {
				return nil, err
			}
			sr.Sources[pl] = againstFrozen(s, fp.SHA256[arch])
		}
		return sr, nil
	})
	sr, _ := v.(toolread.SourceRead)
	sr.Pending, sr.Err = pending, err
	return sr
}

func debPool(u string) string {
	if i := strings.Index(u, "/pool/"); i >= 0 {
		return u[:i+1]
	}
	return ""
}

func snapshotTime(s string) time.Time {
	t, _ := time.Parse("20060102T150405Z", s)
	return t
}

func (a *App) WriteFrozen(spaceID core.ID, tool string) {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return
	}
	lock := pick(a.toolLocks().Of(string(spaceID)), sp.Sandbox.Toolchains)
	if _, ok := lock[tool]; !ok || frozenNames(sp.Sandbox, sp.Sandbox.Toolchains)[tool] {
		return
	}
	a.background(func() {
		if err := a.writeFrozenOf(sp, lock, []string{tool}); err != nil {
			a.post(func() {
				a.apply(a.clock(), core.AddNotice{Notice: core.Notice{Title: "Couldn't write the hashes to space.yml", Body: spaceWriteWords(a.State.PlaceNameOfPath(sp.Path), expandPath(a.Files, sp.Path), err) + ".", SpacePath: sp.Path}})
			})
		}
	})
}

func (a *App) UpdateHere(spaceID core.ID, tool string, ft core.FrozenTool) {
	now := a.clock()
	a.background(func() {
		locks := a.toolLocks()
		next := tools.Lock{}
		for k, v := range locks.Of(string(spaceID)) {
			next[k] = v
		}
		e := tools.FromFrozen(ft)
		e.Resolved, e.Checked = now, now
		next[tool] = e
		locks.Set(string(spaceID), next)
		_ = locks.Save()
		a.post(func() {})
	})
}

func (a *App) AcceptHeld(spaceID core.ID, tool string) {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return
	}
	ft, ok := sp.Sandbox.Frozen[tool]
	if !ok {
		return
	}
	now := a.clock()
	a.background(func() {
		locks := a.toolLocks()
		lock := locks.Of(string(spaceID))
		next := tools.Lock{}
		for k, v := range lock {
			next[k] = v
		}
		e := tools.FromFrozen(ft)
		e.Resolved, e.Checked = now, now
		next[tool] = e
		locks.Set(string(spaceID), next)
		_ = locks.Save()
		t := &a.sbx.tools
		t.mu.Lock()
		t.held[spaceID] = slices.DeleteFunc(slices.Clone(t.held[spaceID]), func(h tools.Held) bool { return h.Tool == tool })
		t.mu.Unlock()
		a.post(func() {})
	})
}

func (a *App) gh(ctx context.Context, p string, v any) error {
	b, err := a.lookup().Get.Get(ctx, "https://api.github.com/"+p)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

type ghRelease struct {
	Tag        string    `json:"tag_name"`
	Draft      bool      `json:"draft"`
	Prerelease bool      `json:"prerelease"`
	Published  time.Time `json:"published_at"`
	Author     struct {
		Login string `json:"login"`
	} `json:"author"`
	Assets []struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func (a *App) OwnRelease(repo, tag string) toolread.OwnReleaseRead {
	v, pending, err := a.catRead("release\x00"+repo+"\x00"+tag, catTTL, func(ctx context.Context) (any, error) {
		var out toolread.OwnReleaseRead
		var r struct {
			Private bool      `json:"private"`
			Stars   int       `json:"stargazers_count"`
			Created time.Time `json:"created_at"`
			License *struct {
				SPDX string `json:"spdx_id"`
			} `json:"license"`
		}
		if err := a.gh(ctx, "repos/"+repo, &r); err != nil {
			var se *provenance.StatusError
			if errors.As(err, &se) {
				out.Status = se.Code
				return out, nil
			}
			return nil, err
		}
		var rels []ghRelease
		if err := a.gh(ctx, "repos/"+repo+"/releases?per_page=100", &rels); err != nil {
			return nil, err
		}
		rels = slices.DeleteFunc(rels, func(x ghRelease) bool {
			return x.Draft || x.Prerelease
		})
		slices.SortStableFunc(rels, func(x, y ghRelease) int {
			return tools.Compare(strings.TrimPrefix(y.Tag, "v"), strings.TrimPrefix(x.Tag, "v"))
		})
		if len(rels) == 0 {
			return nil, fmt.Errorf("%s has no release with files", repo)
		}
		lic := ""
		if r.License != nil && r.License.SPDX != "NOASSERTION" {
			lic = " · " + r.License.SPDX
		}
		out.Private = r.Private
		out.Repo = "github.com/" + repo + lic + " · since " + r.Created.Format("2006-01-02") + " · " + strconv.Itoa(r.Stars) + " stars · releases by " + rels[0].Author.Login
		out.Login = a.GitHubAuth().Login
		out.Count = len(rels)
		i := 0
		for j, x := range rels {
			out.Tags = append(out.Tags, x.Tag)
			if x.Tag == tag {
				i = j
			}
		}
		rel := rels[i]
		out.Tag, out.Published = rel.Tag, rel.Published.Format("2006-01-02")
		var names []string
		for _, as := range rel.Assets {
			out.Assets = append(out.Assets, toolread.OwnAsset{Name: as.Name, URL: as.URL, Size: as.Size})
			names = append(names, as.Name)
		}
		out.Matched = tools.MatchAssets(names)
		return out, nil
	})
	rr, _ := v.(toolread.OwnReleaseRead)
	rr.Pending, rr.Err = pending, err
	return rr
}

func (a *App) OwnAddress(addr string) toolread.OwnAddressRead {
	v, pending, err := a.catRead("address\x00"+addr, catTTL, func(ctx context.Context) (any, error) {
		l := a.lookup()
		out := toolread.OwnAddressRead{Platforms: map[tools.Platform]toolread.OwnCandidate{}}
		if why := spacefile.HTTPSProblem(addr); why != "" {
			return nil, errors.New("the address " + why)
		}
		code, _, err := l.Hop.Hop(ctx, addr)
		if err != nil {
			return nil, err
		}
		if code == http.StatusUnauthorized || code == http.StatusForbidden || code == http.StatusNotFound {
			out.Status = code
			return out, nil
		}
		out.Format = formatOf(addr)
		pt, ok := tools.FindPattern(addr)
		if !ok {
			return out, nil
		}
		out.Pattern, out.Found = pt, true
		for _, p := range tools.Platforms {
			cands := pt.Candidates(p, pt.Version)
			if p == pt.Platform {
				cands = []string{addr}
			}
			for _, u := range cands {
				code, _, err := l.Hop.Hop(ctx, u)
				if err == nil && code >= 200 && code < 400 {
					out.Platforms[p] = toolread.OwnCandidate{URL: u, Found: true}
					break
				}
			}
		}
		return out, nil
	})
	ar, _ := v.(toolread.OwnAddressRead)
	ar.Pending, ar.Err = pending, err
	return ar
}

func formatOf(addr string) string {
	switch {
	case strings.HasSuffix(addr, ".tar.gz"), strings.HasSuffix(addr, ".tgz"):
		return "a tar.gz"
	case strings.HasSuffix(addr, ".tar.xz"):
		return "a tar.xz"
	case strings.HasSuffix(addr, ".zip"):
		return "a zip"
	case strings.HasSuffix(addr, ".gz"), strings.HasSuffix(addr, ".xz"):
		return "a single compressed file"
	}
	return "a single file"
}

func (a *App) OwnFiles(req toolread.OwnFilesRequest) toolread.OwnFilesRead {
	b, _ := json.Marshal(req)
	key := "files\x00" + string(b)
	var on tryOn
	var root string
	read := func(core.Secret) error { return nil }
	if !a.catKnown(key, catTTL) {
		on = a.tryOnOf(req.Space)
		if sp, ok := a.State.Space(req.Space); ok {
			root = expandPath(a.Files, sp.Path)
			read = a.sheetSecretRead(sp)
		}
	}
	v, pending, err := a.catRead(key, catTTL, func(ctx context.Context) (any, error) {
		dir := filepath.Join(a.sandboxCache(), "tools", "own-downloads")
		if err := a.Files.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		hdr, err := a.signInHeader(ctx, req, root, read)
		if err != nil {
			return nil, err
		}
		out := toolread.OwnFilesRead{Sources: map[tools.Platform]provenance.Source{}}
		ft := core.FrozenTool{For: req.Version, Version: req.Version, Backend: "http:" + req.Name, Files: map[string]core.FrozenFile{}, Own: &req.Own}
		out.Sizes = tools.Sizes{}
		l := a.lookup()
		first := true
		usual := a.usual()
		var stepOp string
		var stepSince time.Time
		step := func(what, op string, done, total int) {
			now := a.now()
			if stepOp != "" {
				usual.Add(perf.ThisMac, stepOp, now.Sub(stepSince), now)
			}
			stepOp, stepSince = op, now
			w := core.StepWait{What: what, Since: now}
			if op != "" {
				w.Typical = usual.Typical(perf.ThisMac, op)
				w.Forecast = usual.Forecast(perf.ThisMac, op, now)
			}
			if total > 1 {
				w.Done, w.Total, w.Unit = int64(done), int64(total), core.WaitFiles
			}
			a.catDoing(key, w)
		}
		host := "the file's host"
		if repoSource, ok := strings.CutPrefix(req.Own.Source, "github:"); ok && repoSource != "" {
			host = "GitHub"
		}
		nth := 0
		try := tryPlatform()
		if _, ok := req.URLs[try]; !ok {
			for _, p := range tools.Platforms {
				if _, ok := req.URLs[p]; ok && p != tools.MacArm64 {
					try = p
					break
				}
			}
		}
		var tried, triedName string
		defer func() {
			if tried != "" {
				_ = a.Files.Remove(tried)
			}
		}()
		for _, p := range tools.Platforms {
			u, ok := req.URLs[p]
			if !ok {
				continue
			}
			nth++
			step(host+" is sending "+path.Base(u), "", nth, len(req.URLs))
			f, err := a.Files.CreateTemp(dir, "dl-*")
			if err != nil {
				return nil, err
			}
			sum, n, err := download(ctx, u, f, hdr)
			if err != nil {
				f.Close()
				_ = a.Files.Remove(f.Name())
				return nil, fmt.Errorf("%s's file: %w", p, err)
			}
			ft.Files[string(p)] = core.FrozenFile{URL: u, Checksum: "sha256:" + sum}
			out.Sizes[p] = n
			name := path.Base(u)
			step("bento is checking where "+name+" comes from and its signature", "tools/own/verify", nth, len(req.URLs))
			s, err := sourceOf(ctx, l, u, &provenance.Content{Name: name, R: f, Size: n})
			if err == nil {
				out.Sources[p] = s
			}
			if first {
				out.Inside = inside(f, n, name)
				first = false
			}
			f.Close()
			if p == try {
				tried, triedName = f.Name(), name
			} else {
				_ = a.Files.Remove(f.Name())
			}
		}
		out.Frozen = ft
		if tried != "" {
			step("Docker is trying "+triedName+" in a throwaway container", "tools/own/try", 0, 0)
			a.tryTool(ctx, on, req, tried, triedName, &out)
		}
		step("", "", 0, 0)
		return out, nil
	})
	r, _ := v.(toolread.OwnFilesRead)
	r.Pending, r.Err = pending, err
	if pending {
		r.Wait = a.catWait(key)
	}
	return r
}

func download(ctx context.Context, u string, f io.Writer, hdr http.Header) (string, int64, error) {
	c := &http.Client{Timeout: 20 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 5 {
			return errors.New("more than 5 redirects")
		}
		from := via[0].URL.Hostname()
		to := req.URL.Hostname()
		if to != from && !(from == "github.com" && strings.HasSuffix(to, ".githubusercontent.com")) {
			return fmt.Errorf("the download redirects to %s, another host: bento stops there", to)
		}
		return release.KeepSignIn(slices.Collect(maps.Keys(hdr)))(req, via)
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", 0, err
	}
	for k, vs := range hdr {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	resp, err := c.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("%s answered %d", u, resp.StatusCode)
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), resp.Body)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func inside(f files.File, size int64, name string) []toolread.OwnEntry {
	var out []toolread.OwnEntry
	dirs := map[string]bool{}
	add := func(p string, mode os.FileMode, dir bool) {
		p = strings.TrimSuffix(strings.TrimPrefix(p, "./"), "/")
		if p == "" {
			return
		}
		for d := path.Dir(p); d != "." && d != "/"; d = path.Dir(d) {
			if !dirs[d] {
				dirs[d] = true
				out = append(out, toolread.OwnEntry{Path: d, Dir: true})
			}
		}
		if dir {
			if !dirs[p] {
				dirs[p] = true
				out = append(out, toolread.OwnEntry{Path: p, Dir: true})
			}
			return
		}
		out = append(out, toolread.OwnEntry{Path: p, Exec: mode&0o111 != 0})
	}
	readTar := func(r io.Reader) {
		tr := tar.NewReader(r)
		for {
			h, err := tr.Next()
			if err != nil {
				return
			}
			add(h.Name, os.FileMode(h.Mode), h.Typeflag == tar.TypeDir)
		}
	}
	switch {
	case strings.HasSuffix(name, ".tar.gz"), strings.HasSuffix(name, ".tgz"):
		_, _ = f.Seek(0, io.SeekStart)
		if gz, err := gzip.NewReader(f); err == nil {
			readTar(gz)
		}
	case strings.HasSuffix(name, ".tar.xz"):
		_, _ = f.Seek(0, io.SeekStart)
		if xr, err := xz.NewReader(f); err == nil {
			readTar(xr)
		}
	case strings.HasSuffix(name, ".zip"):
		if zr, err := zip.NewReader(f, size); err == nil {
			for _, zf := range zr.File {
				add(zf.Name, zf.Mode(), zf.FileInfo().IsDir())
			}
		}
	default:
		return []toolread.OwnEntry{{Path: name, Exec: true}}
	}
	slices.SortStableFunc(out, func(x, y toolread.OwnEntry) int { return strings.Compare(x.Path, y.Path) })
	return out
}

func (a *App) noteTeamMoved(sp core.Space, moved []tools.Moved) {
	if len(moved) == 0 {
		return
	}
	a.lastCommitThen(expandPath(a.Files, sp.Path), spacefile.Project.Rel(), func(by, when string) {
		if by != "" {
			by += ", " + when
		}
		t := &a.sbx.tools
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.moved == nil {
			t.moved = map[core.ID][]tools.Moved{}
		}
		for _, m := range moved {
			m.By = by
			list := slices.DeleteFunc(slices.Clone(t.moved[sp.ID]), func(x tools.Moved) bool { return x.Tool == m.Tool })
			t.moved[sp.ID] = append(list, m)
		}
	})
}

func (a *App) TeamMovedOK(spaceID core.ID, tool string) {
	t := &a.sbx.tools
	t.mu.Lock()
	if t.moved != nil {
		t.moved[spaceID] = slices.DeleteFunc(slices.Clone(t.moved[spaceID]), func(m tools.Moved) bool { return m.Tool == tool })
	}
	t.mu.Unlock()
}

func (a *App) KeepForMe(spaceID core.ID, tool string, was core.FrozenTool) {
	sp, ok := a.State.Space(spaceID)
	if !ok || sp.Path == "" {
		return
	}
	root := expandPath(a.Files, sp.Path)
	a.background(func() {
		err := spacefile.SetValue(a.Files, root, spacefile.Mine, spacefile.JoinPath("tools", tool), yamlScalar(was.For))
		if err == nil {
			err = spacefile.SetFrozen(a.Files, root, spacefile.Mine, tool, &was)
		}
		a.post(func() {
			if err != nil {
				a.apply(a.clock(), core.AddNotice{Notice: core.Notice{Title: "Couldn't keep " + tool + " " + was.Version + " in " + spacefile.LocalName, Body: fullStop(spaceWriteWords(a.State.PlaceNameOfPath(root), root, err)), SpacePath: sp.Path}})
				return
			}
			a.TeamMovedOK(spaceID, tool)
			t := &a.sbx.tools
			t.mu.Lock()
			if t.held != nil {
				t.held[spaceID] = slices.DeleteFunc(slices.Clone(t.held[spaceID]), func(h tools.Held) bool { return h.Tool == tool })
			}
			t.mu.Unlock()
			if f, err := spacefile.Read(a.Files, root); err == nil {
				a.spaceFiles[spaceID] = f.Hash
			}
			if err := a.loadSpaceFile(a.clock(), spaceID); err != nil {
				a.apply(a.clock(), unreadNotice(sp, err))
			}
		})
	})
}

func (a *App) CompareCommits(repo, base, head string) toolread.CompareRead {
	v, pending, err := a.catRead("compare\x00"+repo+"\x00"+base+"\x00"+head, catTTL, func(ctx context.Context) (any, error) {
		var c struct {
			Total   int `json:"total_commits"`
			Commits []struct {
				Author *struct {
					Login string `json:"login"`
				} `json:"author"`
				Commit struct {
					Author struct {
						Name string `json:"name"`
					} `json:"author"`
				} `json:"commit"`
			} `json:"commits"`
			Files []struct {
				Additions int `json:"additions"`
				Deletions int `json:"deletions"`
			} `json:"files"`
		}
		if err := a.gh(ctx, "repos/"+repo+"/compare/"+base+"..."+head, &c); err != nil {
			return nil, err
		}
		return compareOf(c.Total, func(yield func(string) bool) {
			for _, x := range c.Commits {
				name := x.Commit.Author.Name
				if name == "" && x.Author != nil {
					name = x.Author.Login
				}
				if !yield(name) {
					return
				}
			}
		}, len(c.Files), func(yield func(int, int) bool) {
			for _, f := range c.Files {
				if !yield(f.Additions, f.Deletions) {
					return
				}
			}
		}), nil
	})
	r, _ := v.(toolread.CompareRead)
	r.Pending, r.Err = pending, err
	return r
}

func compareOf(total int, authors iter.Seq[string], files int, lines iter.Seq2[int, int]) toolread.CompareRead {
	out := toolread.CompareRead{Commits: total, Files: files}
	n := map[string]int{}
	var order []string
	for a := range authors {
		if n[a] == 0 {
			order = append(order, a)
		}
		n[a]++
	}
	slices.SortStableFunc(order, func(x, y string) int { return n[y] - n[x] })
	for _, a := range order {
		out.Authors = append(out.Authors, a+" ("+strconv.Itoa(n[a])+")")
	}
	for add, del := range lines {
		out.Additions += add
		out.Deletions += del
	}
	return out
}

func (a *App) page(ctx context.Context, u string) ([]byte, error) {
	if a.Sandbox.Page != nil {
		return a.Sandbox.Page(ctx, u)
	}
	if !strings.HasPrefix(u, "https://") {
		return nil, fmt.Errorf("%s isn't an https:// address", u)
	}
	return a.lookup().Get.Get(ctx, u)
}

func (a *App) OwnVersions(u, pattern, path string) toolread.VersionsRead {
	v, pending, err := a.catRead("versions\x00"+u+"\x00"+pattern+"\x00"+path, time.Minute, func(ctx context.Context) (any, error) {
		b, err := a.page(ctx, u)
		if err != nil {
			return nil, err
		}
		return tools.ListedVersions(b, pattern, path)
	})
	listed, _ := v.([]string)
	return toolread.VersionsRead{Pending: pending, Err: err, Listed: listed}
}

func (a *App) ownNewer(ctx context.Context, lock tools.Lock, now time.Time) tools.Lock {
	pages := map[string][]string{}
	for _, name := range lock.Names() {
		e := lock[name]
		if e.Own == nil || e.Own.VersionList == "" || now.Sub(e.Checked) < tools.CheckEvery {
			continue
		}
		key := e.Own.VersionList + "\x00" + e.Own.VersionRegex + "\x00" + e.Own.VersionJSONPath
		listed, ok := pages[key]
		if !ok {
			b, err := a.page(ctx, e.Own.VersionList)
			if err == nil {
				listed, err = tools.ListedVersions(b, e.Own.VersionRegex, e.Own.VersionJSONPath)
			}
			if err != nil {
				continue
			}
			pages[key] = listed
		}
		e.See(tools.NewerListed(listed, e.Version), now)
		e.Checked = now
		lock[name] = e
	}
	return lock
}

func (a *App) signInHeader(ctx context.Context, req toolread.OwnFilesRequest, dir string, read func(core.Secret) error) (http.Header, error) {
	if req.Own.SignIn == "" {
		return nil, nil
	}
	var token string
	switch req.Own.SignIn {
	case core.SignInGitHub:
		for _, p := range slices.Sorted(maps.Keys(req.URLs)) {
			if u := req.URLs[p]; !release.GitHubHost(u) {
				return nil, saidErr{fmt.Errorf("It signs in with your GitHub account, and its download %s isn't GitHub's. Bento sends that sign-in only to GitHub.", u)}
			}
		}
		token = a.currentToken()
		if token == "" {
			return nil, saidErr{errors.New("It signs in with your GitHub account, and bento isn't signed in to GitHub. Sign in in Settings › GitHub.")}
		}
	default:
		sec := req.Secret
		if sec == nil || sec.Name != req.Own.SignIn {
			return nil, saidErr{fmt.Errorf("It signs in with the secret %s, which the sheet doesn't have.", req.Own.SignIn)}
		}
		if sec.Delivery != core.DeliverTools {
			return nil, saidErr{fmt.Errorf("%s reaches the agents too. A download's sign-in takes a secret for bento's downloads only.", sec.Name)}
		}
		approved := func(cmd string) bool { return slices.Contains(req.Approved, cmd) }
		v, st := a.resolver().Resolve(ctx, req.Space, dir, *sec, secrets.May{Run: approved, Read: read}, true)
		if v.Empty() {
			return nil, saidErr{fmt.Errorf("The secret %s has no value. %s", sec.Name, fullStop(st.Err))}
		}
		token = v.Reveal()
	}
	name, scheme := tools.SignInHeader(req.Own)
	value := token
	if scheme != "" {
		value = scheme + " " + token
	}
	h := http.Header{}
	h.Set(name, value)
	return h, nil
}

const npmTimeout = 2 * time.Minute

func (a *App) npmRegistry() *tools.NpmRegistry {
	client := &http.Client{Timeout: npmTimeout}
	return &tools.NpmRegistry{Get: func(ctx context.Context, addr string) (io.ReadCloser, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			return nil, fmt.Errorf("%s answered %s", req.URL.Host, resp.Status)
		}
		return resp.Body, nil
	}}
}

const goProxyTimeout = 5 * time.Minute

func (a *App) goProxy() *tools.GoProxy {
	client := &http.Client{Timeout: goProxyTimeout}
	return &tools.GoProxy{Get: func(ctx context.Context, addr string) (io.ReadCloser, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
			_ = resp.Body.Close()
			return nil, fmt.Errorf("%s answered %s: %w", req.URL.Host, resp.Status, tools.ErrNotOnProxy)
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			return nil, fmt.Errorf("%s answered %s", req.URL.Host, resp.Status)
		}
		return resp.Body, nil
	}}
}
