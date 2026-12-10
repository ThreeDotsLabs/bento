package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/provenance"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

type ToolFreezer interface {
	Freeze(ctx context.Context, r FreezeRequest) (Frozen, error)
	Preview(ctx context.Context, r FreezeRequest) ([]core.ToolFact, error)
}

type FreezeRequest struct {
	Name, Spec, Backend, Source string
	SignIn                      string
	Header                      http.Header
}

type Frozen struct {
	Tool  core.FrozenTool
	Facts []core.ToolFact
}

func (a *App) freezer() ToolFreezer {
	if a.Sandbox.Freezer != nil {
		return a.Sandbox.Freezer
	}
	return realFreezer{a: a, net: provenance.HTTP{}}
}

type realFreezer struct {
	a   *App
	net provenance.HTTP
}

func (f realFreezer) Freeze(ctx context.Context, r FreezeRequest) (Frozen, error) {
	if r.SignIn == core.SignInGitHub {
		f.net.GitHubToken = f.a.currentToken()
	}
	if r.Source == "" {
		return f.resolve(ctx, r)
	}
	if repo, ok := strings.CutPrefix(r.Source, "github:"); ok {
		return f.release(ctx, r, repo)
	}
	return f.address(ctx, r)
}

func (f realFreezer) resolve(ctx context.Context, r FreezeRequest) (Frozen, error) {
	t, ok := tools.Find(r.Name)
	if !ok {
		t = tools.Tool{Name: r.Name, Title: r.Name}
	}
	if tools.IsNpm(r.Name) {
		t = tools.NpmTool(r.Name, tools.Entry{})
	}
	if tools.IsGo(r.Name) {
		t = tools.GoTool(r.Name, tools.Entry{}, "")
	}
	src, err := f.a.toolSource(ctx)
	if err != nil {
		return Frozen{}, err
	}
	e, err := tools.Resolve(ctx, src, t, r.Spec, f.a.now())
	if err != nil {
		return Frozen{}, err
	}
	if e.Backend == "" {
		e.Backend = r.Backend
	}
	return Frozen{Tool: e.Frozen()}, nil
}

func (f realFreezer) release(ctx context.Context, r FreezeRequest, repo string) (Frozen, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return Frozen{}, fmt.Errorf("source %q isn't github:owner/repo", r.Source)
	}
	rel, err := f.releaseAt(ctx, owner, name, r.Spec)
	if err != nil {
		return Frozen{}, err
	}
	var names []string
	byName := map[string]provenance.Asset{}
	for _, as := range rel.Assets {
		names = append(names, as.Name)
		byName[as.Name] = as
	}
	m := tools.MatchAssets(names)
	if len(m.Files) == 0 {
		return Frozen{}, fmt.Errorf("%s/%s %s has no file for linux-arm64, linux-x64 or macos-arm64 (%s)", owner, name, rel.Tag, strings.Join(names, ", "))
	}
	urls := map[tools.Platform]string{}
	for p, n := range m.Files {
		urls[p] = byName[n].URL
	}
	version := strings.TrimPrefix(rel.Tag, "v")
	dl := &keepFirst{d: downloads{net: f.net}}
	own := core.OwnTool{Source: r.Source}
	ft, _, err := tools.Freeze(ctx, dl, r.Name, version, urls, own)
	if err != nil {
		return Frozen{}, err
	}
	ft.For = specOr(r.Spec, version)
	ft.Own.Bin, ft.Own.BinPath = ownCommandIn(r.Name, dl.name, dl.b)
	facts := []core.ToolFact{{Name: "From", Text: "GitHub release " + owner + "/" + name + " " + rel.Tag + ", published " + rel.Published.Format("2006-01-02") + " by " + rel.Author}}
	facts = append(facts, agreeFacts(ft, byName, m.Files)...)
	if !rel.Immutable {
		facts = append(facts, core.ToolFact{Name: "Released", Text: "not immutable: the author can replace the files under this version; the frozen hash catches it", Mark: core.FactWarn})
	}
	return Frozen{Tool: ft, Facts: facts}, nil
}

func (f realFreezer) releaseAt(ctx context.Context, owner, name, spec string) (provenance.Release, error) {
	if spec == "" || spec == "latest" {
		return provenance.ReleaseOf(ctx, f.net, owner, name, "latest")
	}
	rel, err := provenance.ReleaseOf(ctx, f.net, owner, name, "v"+strings.TrimPrefix(spec, "v"))
	if err == nil {
		return rel, nil
	}
	return provenance.ReleaseOf(ctx, f.net, owner, name, strings.TrimPrefix(spec, "v"))
}

func agreeFacts(ft core.FrozenTool, assets map[string]provenance.Asset, files map[tools.Platform]string) []core.ToolFact {
	agree, differ := 0, []string{}
	for p, n := range files {
		got := strings.TrimPrefix(ft.Files[string(p)].Checksum, "sha256:")
		switch d := assets[n].Digest; {
		case d == got:
			agree++
		case d != "":
			differ = append(differ, string(p))
		}
	}
	switch {
	case len(differ) > 0:
		return []core.ToolFact{{Name: "Checked by", Text: "GitHub's digest differs for " + strings.Join(differ, ", ") + ": the file changed after its upload", Mark: core.FactWarn}}
	case agree == len(files):
		return []core.ToolFact{{Name: "Checked by", Text: "GitHub's digest of the upload agrees; no signature or checksum of the author's (the hash bento froze is yours)", Mark: core.FactWarn}}
	}
	return []core.ToolFact{{Name: "Checked by", Text: "only the hash bento froze now: nothing of the author's vouches for the file", Mark: core.FactWarn}}
}

func (f realFreezer) address(ctx context.Context, r FreezeRequest) (Frozen, error) {
	if !strings.HasPrefix(r.Source, "https://") {
		return Frozen{}, fmt.Errorf("source %q is neither github:owner/repo nor an https address", r.Source)
	}
	pt, ok := tools.FindPattern(r.Source)
	if !ok {
		return Frozen{}, fmt.Errorf("bento finds no version and platform in %s: give the address of one platform's file (…-1.2.3-linux-arm64.tar.gz)", r.Source)
	}
	version := pt.Version
	if s := strings.TrimPrefix(r.Spec, "v"); s != "" && s != "latest" {
		version = s
	}
	urls := map[tools.Platform]string{}
	var missing []string
	var dl *keepFirst
	if r.Header != nil {
		urls[pt.Platform] = r.Source
		version = pt.Version
		for _, p := range tools.Platforms {
			if p != pt.Platform {
				missing = append(missing, string(p))
			}
		}
		dl = &keepFirst{d: signedDownloads{hdr: r.Header}}
	}
	if r.Header == nil {
		if _, err := provenance.FollowRedirects(ctx, f.net, r.Source); asksSignIn(err) != nil {
			return Frozen{}, err
		}
	}
	for _, p := range tools.Platforms {
		if r.Header != nil {
			break
		}
		cands := pt.Candidates(p, version)
		if p == pt.Platform && version == pt.Version {
			cands = []string{r.Source}
		}
		for _, u := range cands {
			if _, err := provenance.FollowRedirects(ctx, f.net, u); err == nil {
				urls[p] = u
				break
			}
		}
		if urls[p] == "" {
			missing = append(missing, string(p))
		}
	}
	if dl == nil {
		dl = &keepFirst{d: downloads{net: f.net}}
	}
	ft, _, err := tools.Freeze(ctx, dl, r.Name, version, urls, core.OwnTool{Source: pt.Text})
	if err != nil {
		return Frozen{}, err
	}
	ft.For = version
	ft.Own.Bin, ft.Own.BinPath = ownCommandIn(r.Name, dl.name, dl.b)
	host := r.Source
	if i := strings.Index(host[len("https://"):], "/"); i >= 0 {
		host = host[len("https://") : len("https://")+i]
	}
	facts := []core.ToolFact{
		{Name: "From", Text: "an address of yours on " + host + ": " + pt.Text},
		{Name: "Checked by", Text: "only the hash bento froze now: nothing of the author's vouches for the file", Mark: core.FactWarn},
	}
	if len(missing) > 0 {
		facts = append(facts, core.ToolFact{Name: "Platforms", Text: "no file found for " + strings.Join(missing, ", ") + ": agents there start without it", Mark: core.FactWarn})
	}
	return Frozen{Tool: ft, Facts: facts}, nil
}

func (f realFreezer) Preview(ctx context.Context, r FreezeRequest) ([]core.ToolFact, error) {
	if repo, ok := strings.CutPrefix(r.Source, "github:"); ok {
		owner, name, _ := strings.Cut(repo, "/")
		rel, err := f.releaseAt(ctx, owner, name, r.Spec)
		if err != nil {
			return nil, err
		}
		var names []string
		size := map[string]int64{}
		for _, as := range rel.Assets {
			names = append(names, as.Name)
			size[as.Name] = as.Size
		}
		m := tools.MatchAssets(names)
		facts := []core.ToolFact{{Name: "From", Text: "GitHub release " + repo + " " + rel.Tag + ", published " + rel.Published.Format("2006-01-02") + " by " + rel.Author}}
		for _, p := range tools.Platforms {
			if n, ok := m.Files[p]; ok {
				facts = append(facts, core.ToolFact{Name: string(p), Text: fmt.Sprintf("%s · %.1f MB", n, float64(size[n])/1e6)})
			}
		}
		if len(m.Missing) > 0 {
			var ps []string
			for _, p := range m.Missing {
				ps = append(ps, string(p))
			}
			facts = append(facts, core.ToolFact{Name: "Platforms", Text: "no file for " + strings.Join(ps, ", "), Mark: core.FactWarn})
		}
		if !rel.Immutable {
			facts = append(facts, core.ToolFact{Name: "Released", Text: "not immutable: the author can replace the files under this version; the frozen hash catches it", Mark: core.FactWarn})
		}
		return facts, nil
	}
	pt, ok := tools.FindPattern(r.Source)
	if !ok {
		return nil, fmt.Errorf("bento finds no version and platform in %s", r.Source)
	}
	facts := []core.ToolFact{{Name: "From", Text: "an address of yours: " + pt.Text + " (version " + pt.Version + ")"}}
	for _, p := range tools.Platforms {
		if c := pt.Candidates(p, pt.Version); len(c) > 0 {
			facts = append(facts, core.ToolFact{Name: string(p), Text: c[0]})
		}
	}
	return append(facts, core.ToolFact{Name: "Checked by", Text: "only the hash bento freezes: nothing of the author's vouches for the file", Mark: core.FactWarn}), nil
}

func specOr(spec, version string) string {
	if spec == "" || spec == "latest" {
		return version
	}
	return strings.TrimPrefix(spec, "v")
}

type downloads struct{ net provenance.HTTP }

func (d downloads) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	chain, err := provenance.FollowRedirects(ctx, d.net, url)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, chain.Final, nil)
	if err != nil {
		return nil, err
	}
	c := *http.DefaultClient
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, &provenance.StatusError{URL: chain.Final, Code: resp.StatusCode}
	}
	return resp.Body, nil
}

type keepFirst struct {
	d    tools.Downloader
	name string
	b    []byte
}

const maxInspect = 256 << 20

func (k *keepFirst) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	r, err := k.d.Open(ctx, url)
	if err != nil || k.name != "" {
		return r, err
	}
	k.name = url[strings.LastIndex(url, "/")+1:]
	return struct {
		io.Reader
		io.Closer
	}{io.TeeReader(r, &capped{b: &k.b}), r}, nil
}

type capped struct{ b *[]byte }

func (c *capped) Write(p []byte) (int, error) {
	if len(*c.b)+len(p) <= maxInspect {
		*c.b = append(*c.b, p...)
	}
	return len(p), nil
}

func ownCommandIn(name, file string, b []byte) (bin, binPath string) {
	format := archiveOf(file)
	if format == "" {
		return name, ""
	}
	for _, p := range archiveEntries(format, b) {
		if p.exec && (p.path == name || strings.HasSuffix(p.path, "/"+name)) {
			if i := strings.LastIndex(p.path, "/"); i >= 0 {
				return "", p.path[:i]
			}
			return "", ""
		}
	}
	return "", ""
}

func archiveOf(file string) string {
	for _, ext := range []string{".tar.gz", ".tgz", ".tar.xz", ".zip"} {
		if strings.HasSuffix(file, ext) {
			return ext
		}
	}
	return ""
}

var errNoArchive = errors.New("not an archive bento reads")

type entry struct {
	path string
	exec bool
}

func archiveEntries(format string, b []byte) []entry {
	out, err := listArchive(format, bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil
	}
	return out
}

func asksSignIn(err error) *provenance.StatusError {
	var se *provenance.StatusError
	if errors.As(err, &se) && (se.Code == http.StatusUnauthorized || se.Code == http.StatusForbidden) {
		return se
	}
	return nil
}

type signedDownloads struct{ hdr http.Header }

func (d signedDownloads) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	pr, pw := io.Pipe()
	crash.Go("downloading a tool's file", func() {
		err := errors.New("the download stopped")
		defer func() { pw.CloseWithError(err) }()
		_, _, err = download(ctx, url, pw, d.hdr)
	})
	return pr, nil
}
