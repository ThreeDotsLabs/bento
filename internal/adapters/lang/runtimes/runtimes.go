package runtimes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/langkit"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

func Dir(dataDir string) string { return filepath.Join(dataDir, "lsp", "runtimes") }

type Got struct {
	server.Runtime
	Full string
	For  string
	Size int64
}

func dirOf(dataDir string, r server.Runtime) string {
	return filepath.Join(Dir(dataDir), string(r.Kind)+"_"+r.Version)
}

func noteOf(dataDir string, r server.Runtime) string { return dirOf(dataDir, r) + ".json" }

func Installed(fsys files.FS, dataDir string) []Got {
	if dataDir == "" {
		return nil
	}
	notes, _ := fsys.Glob(filepath.Join(Dir(dataDir), "*.json"))
	var out []Got
	for _, n := range notes {
		b, err := fsys.ReadFile(n)
		if err != nil {
			continue
		}
		var g Got
		if json.Unmarshal(b, &g) != nil || g.Version == "" {
			continue
		}
		if _, err := fsys.Stat(dirOf(dataDir, g.Runtime)); err == nil {
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return langkit.CompareVersions(out[i].Version, out[j].Version) < 0
	})
	return out
}

type Offer struct {
	server.Runtime
	Full  string
	From  string
	Asset langkit.Asset
}

func (o Offer) Note() string {
	sum := "SHA-256"
	if o.Asset.SHA512 != "" {
		sum = "SHA-512"
	}
	size := ""
	if o.Asset.Size > 0 {
		size = fmt.Sprintf("%d MB ", langkit.MB(o.Asset.Size))
	}
	return "downloads " + size + "from " + o.From + " into bento's data folder, checked against its " + sum
}

type NoBuild struct {
	Runtime server.Runtime
	From    string
	On      langkit.Platform
}

func (e *NoBuild) Error() string {
	for_ := map[langkit.Platform]string{langkit.DarwinARM64: "Apple silicon", langkit.DarwinAMD64: "Intel Macs"}[e.On]
	if for_ == "" {
		for_ = "Linux on " + e.On.Arch()
	}
	return e.From + " has no " + e.Runtime.Title() + " for " + for_
}

type NoRoom struct {
	Runtime    server.Runtime
	Need, Free int64
}

func (e *NoRoom) Error() string {
	return fmt.Sprintf("getting %s needs %d MB; the disk has %d MB free", e.Runtime.Title(), langkit.MB(e.Need), langkit.MB(e.Free))
}

type Source struct {
	Fetch    langkit.Fetch
	Platform langkit.Platform
	Free     func(dir string) (int64, bool)
	Size     func(ctx context.Context, url string) int64
}

func (s Source) on() langkit.Platform {
	return langkit.Source{Platform: s.Platform}.On()
}

func (s Source) read(ctx context.Context, url string) ([]byte, error) {
	fetch := s.Fetch
	if fetch == nil {
		fetch = langkit.HTTPFetch
	}
	body, err := fetch(ctx, url)
	if err != nil {
		return nil, &server.DownloadError{Err: err}
	}
	defer body.Close()
	b, err := io.ReadAll(io.LimitReader(body, 32<<20))
	if err != nil {
		return nil, &server.DownloadError{Err: err}
	}
	return b, nil
}

func (s Source) Find(ctx context.Context, r server.Runtime) (Offer, error) {
	if r.Kind == server.DotNet {
		return s.findDotNet(ctx, r)
	}
	return s.findJava(ctx, r)
}

func (s Source) findJava(ctx context.Context, r server.Runtime) (Offer, error) {
	os, arch := platformWords(s.on())
	b, err := s.read(ctx, "https://api.adoptium.net/v3/assets/latest/"+r.Version+"/hotspot?architecture="+arch+"&image_type=jdk&os="+os)
	none := &NoBuild{Runtime: r, From: "Adoptium", On: s.on()}
	if err != nil {
		if strings.Contains(err.Error(), "404") {
			return Offer{}, none
		}
		return Offer{}, err
	}
	var builds []struct {
		Binary struct {
			Package struct {
				Link, Checksum string
				Size           int64
			}
		}
		Version struct {
			Full string `json:"openjdk_version"`
		}
	}
	if err := json.Unmarshal(b, &builds); err != nil {
		return Offer{}, fmt.Errorf("Adoptium's answer: %w", err)
	}
	if len(builds) == 0 || builds[0].Binary.Package.Checksum == "" {
		return Offer{}, none
	}
	p := builds[0].Binary.Package
	return Offer{Runtime: r, Full: builds[0].Version.Full, From: "Adoptium", Asset: langkit.Asset{URL: p.Link, SHA256: p.Checksum, Size: p.Size, Format: langkit.TarGz}}, nil
}

func platformWords(p langkit.Platform) (os, arch string) {
	goos, goarch, _ := strings.Cut(string(p), "-")
	os, arch = map[string]string{"darwin": "mac"}[goos], map[string]string{"arm64": "aarch64", "amd64": "x64"}[goarch]
	if os == "" {
		os = goos
	}
	return os, arch
}

func (s Source) findDotNet(ctx context.Context, r server.Runtime) (Offer, error) {
	none := &NoBuild{Runtime: r, From: "Microsoft", On: s.on()}
	parts := strings.SplitN(r.Version, ".", 3)
	if len(parts) < 3 {
		return Offer{}, none
	}
	b, err := s.read(ctx, "https://builds.dotnet.microsoft.com/dotnet/release-metadata/"+parts[0]+"."+parts[1]+"/releases.json")
	if err != nil {
		if strings.Contains(err.Error(), "404") {
			return Offer{}, none
		}
		return Offer{}, err
	}
	type file struct{ Name, RID, URL, Hash string }
	type sdk struct {
		Version string
		Files   []file
	}
	var index struct {
		Releases []struct {
			SDK  sdk
			SDKs []sdk
		}
	}
	if err := json.Unmarshal(b, &index); err != nil {
		return Offer{}, fmt.Errorf("Microsoft's release index: %w", err)
	}
	os, arch := platformWords(s.on())
	rid := map[string]string{"mac": "osx"}[os]
	if rid == "" {
		rid = os
	}
	rid += "-" + map[string]string{"aarch64": "arm64"}[arch]
	if arch == "x64" {
		rid += "x64"
	}
	for _, rel := range index.Releases {
		for _, k := range append(rel.SDKs, rel.SDK) {
			if k.Version != r.Version {
				continue
			}
			for _, f := range k.Files {
				if f.RID == rid && strings.HasSuffix(f.Name, ".tar.gz") && f.Hash != "" {
					a := langkit.Asset{URL: f.URL, SHA512: f.Hash, Format: langkit.TarGz}
					if s.Size != nil {
						a.Size = s.Size(ctx, f.URL)
					}
					return Offer{Runtime: r, Full: k.Version, From: "Microsoft", Asset: a}, nil
				}
			}
		}
	}
	return Offer{}, none
}

const unpackedTimes = 3

func (s Source) Install(ctx context.Context, fsys files.FS, dataDir string, o Offer, project string, progress func(string)) error {
	if dataDir == "" {
		return errors.New("bento's data folder is not set")
	}
	if err := fsys.MkdirAll(Dir(dataDir), 0o755); err != nil {
		return err
	}
	if s.Free != nil && o.Asset.Size > 0 {
		if free, ok := s.Free(Dir(dataDir)); ok && free < o.Asset.Size*unpackedTimes {
			return &NoRoom{Runtime: o.Runtime, Need: o.Asset.Size * unpackedTimes, Free: free}
		}
	}
	dir := dirOf(dataDir, o.Runtime)
	if err := langkit.Install(ctx, fsys, s.Fetch, o.Asset, dir, progress); err != nil {
		return err
	}
	if o.Kind == server.Java && javaHomeIn(fsys, dir) == "" {
		_ = fsys.RemoveAll(dir)
		return errors.New("the downloaded Java has no bin/javac")
	}
	b, err := json.Marshal(Got{Runtime: o.Runtime, Full: o.Full, For: project, Size: sizeOf(fsys, dir)})
	if err != nil {
		return err
	}
	return fsys.WriteFile(noteOf(dataDir, o.Runtime), b, 0o644)
}

func Remove(fsys files.FS, dataDir string, r server.Runtime) error {
	if err := fsys.Remove(noteOf(dataDir, r)); err != nil {
		return err
	}
	return fsys.RemoveAll(dirOf(dataDir, r))
}

func sizeOf(fsys files.FS, dir string) int64 {
	var n int64
	_ = fsys.Walk(dir, func(_ string, st fileInfo, err error) error {
		if err == nil && st.Mode().IsRegular() {
			n += st.Size()
		}
		return nil
	})
	return n
}
