package catalog

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/clearsign"
	"github.com/ulikunitz/xz"

	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

type Snapshot struct{ t time.Time }

const snapshotLayout = "20060102T150405Z"

func ParseSnapshot(s string) (Snapshot, error) {
	t, err := time.Parse(snapshotLayout, s)
	if err != nil {
		return Snapshot{}, fmt.Errorf("%q isn't a snapshot.debian.org date like 20261104T000000Z", s)
	}
	return Snapshot{t: t.UTC()}, nil
}

func SnapshotAt(t time.Time) Snapshot { return Snapshot{t: t.UTC().Truncate(time.Second)} }

func (s Snapshot) String() string { return s.t.Format(snapshotLayout) }

func (s Snapshot) Day() string { return s.t.Format("2 January 2006") }

const SnapshotBase = "https://snapshot.debian.org/archive"

type Suite struct{ Name, Archive string }

var Suites = []Suite{
	{Name: "trixie", Archive: "debian"},
	{Name: "trixie-updates", Archive: "debian"},
	{Name: "trixie-security", Archive: "debian-security"},
}

func debArch(p tools.Platform) (string, bool) {
	switch p {
	case tools.LinuxArm64:
		return "arm64", true
	case tools.LinuxX64:
		return "amd64", true
	}
	return "", false
}

//go:embed keys/*.asc
var keyFiles embed.FS

func DebianKeys() (openpgp.EntityList, error) {
	var keys openpgp.EntityList
	names, err := keyFiles.ReadDir("keys")
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		b, err := keyFiles.ReadFile("keys/" + n.Name())
		if err != nil {
			return nil, err
		}
		k, err := openpgp.ReadArmoredKeyRing(bytes.NewReader(b))
		if err != nil {
			return nil, fmt.Errorf("reading Debian's key %s: %w", n.Name(), err)
		}
		keys = append(keys, k...)
	}
	return keys, nil
}

type Debian struct {
	Fetch Fetcher
	Cache Cache
	Keys  openpgp.EntityList
	Base  string
}

type DebianPackage struct {
	Name        string
	Description string
	Maintainer  string
	Provides    []string
	Files       map[tools.Platform]DebFile
}

type DebFile struct {
	Version string
	Suite   string
	URL     string
	Size    int64
	SHA256  string
}

func (f DebFile) Arch(p tools.Platform) string {
	if strings.HasSuffix(f.URL, "_all.deb") {
		return "all"
	}
	if p == tools.LinuxX64 {
		return "amd64"
	}
	return "arm64"
}

type DebianIndex struct {
	Snapshot  Snapshot
	pkgs      map[string]*indexed
	providers map[string][]string
	names     []string
	strs      map[string]string
}

type indexed struct {
	name, desc, maintainer string
	provides               []string
	files                  [2]DebFile
}

func slot(p tools.Platform) int {
	if p == tools.LinuxX64 {
		return 1
	}
	return 0
}

func (e *indexed) pkg() DebianPackage {
	p := DebianPackage{Name: e.name, Description: e.desc, Maintainer: e.maintainer, Provides: e.provides, Files: map[tools.Platform]DebFile{}}
	for _, pl := range []tools.Platform{tools.LinuxArm64, tools.LinuxX64} {
		if f := e.files[slot(pl)]; f.Version != "" {
			p.Files[pl] = f
		}
	}
	return p
}

func (p DebianPackage) Version() (version, suite string) {
	for _, pl := range tools.Platforms {
		if f, ok := p.Files[pl]; ok {
			return f.Version, f.Suite
		}
	}
	return "", ""
}

type NotInDebian struct {
	Name       string
	Snapshot   Snapshot
	ProvidedBy []string
}

func (e NotInDebian) Error() string {
	s := fmt.Sprintf("Debian 13 has no package %s on %s (snapshot.debian.org %s)", e.Name, e.Snapshot.Day(), e.Snapshot)
	if len(e.ProvidedBy) > 0 {
		s += "; it's a name " + strings.Join(e.ProvidedBy, ", ") + " provides"
	}
	return s
}

func (ix *DebianIndex) Lookup(name string) (DebianPackage, error) {
	if e, ok := ix.pkgs[name]; ok {
		return e.pkg(), nil
	}
	return DebianPackage{}, NotInDebian{Name: name, Snapshot: ix.Snapshot, ProvidedBy: ix.providers[name]}
}

func (ix *DebianIndex) intern(s string) string {
	if v, ok := ix.strs[s]; ok {
		return v
	}
	ix.strs[s] = s
	return s
}

func (ix *DebianIndex) Len() int { return len(ix.pkgs) }

func (d Debian) Load(ctx context.Context, snap Snapshot, platforms []tools.Platform) (*DebianIndex, error) {
	ix := &DebianIndex{Snapshot: snap, pkgs: map[string]*indexed{}, providers: map[string][]string{}, strs: map[string]string{}}
	for _, s := range Suites {
		sums, err := d.release(ctx, snap, s)
		if err != nil {
			return nil, err
		}
		for _, p := range platforms {
			arch, ok := debArch(p)
			if !ok {
				return nil, fmt.Errorf("Debian packages are for Linux; %s isn't", p)
			}
			b, err := d.packages(ctx, snap, s, arch, sums)
			if err != nil {
				return nil, err
			}
			if err := ix.add(b, s, p, d.base()+"/"+s.Archive+"/"+snap.String()+"/"); err != nil {
				return nil, fmt.Errorf("reading %s's index for %s: %w", s.Name, arch, err)
			}
		}
	}
	for name, e := range ix.pkgs {
		ix.names = append(ix.names, name)
		for _, v := range e.provides {
			ix.providers[v] = append(ix.providers[v], name)
		}
	}
	slices.Sort(ix.names)
	ix.strs = nil
	for _, ps := range ix.providers {
		slices.Sort(ps)
	}
	return ix, nil
}

func (d Debian) base() string {
	if d.Base != "" {
		return d.Base
	}
	return SnapshotBase
}

func (d Debian) dists(snap Snapshot, s Suite) string {
	return d.base() + "/" + s.Archive + "/" + snap.String() + "/dists/" + s.Name + "/"
}

type sum struct {
	SHA256 string
	Size   int64
}

func (d Debian) release(ctx context.Context, snap Snapshot, s Suite) (map[string]sum, error) {
	key := "debian/" + snap.String() + "/" + s.Name + "/InRelease"
	b, cached := d.Cache.read(key)
	if !cached {
		var err error
		if b, err = d.Fetch.Fetch(ctx, d.dists(snap, s)+"InRelease"); err != nil {
			return nil, fmt.Errorf("snapshot.debian.org didn't give %s's InRelease at %s: %w", s.Name, snap, err)
		}
	}
	text, err := VerifyInRelease(b, d.Keys)
	if err != nil {
		return nil, fmt.Errorf("%s's InRelease at %s: %w", s.Name, snap, err)
	}
	fields, sums := parseRelease(text)
	if fields["Codename"] != s.Name {
		return nil, fmt.Errorf("%s's InRelease at %s is %q's", s.Name, snap, fields["Codename"])
	}
	if !cached {
		if err := d.Cache.write(key, b); err != nil {
			return nil, err
		}
	}
	return sums, nil
}

func (d Debian) packages(ctx context.Context, snap Snapshot, s Suite, arch string, sums map[string]sum) ([]byte, error) {
	path := "main/binary-" + arch + "/Packages.xz"
	want, ok := sums[path]
	if !ok {
		return nil, fmt.Errorf("%s's InRelease at %s lists no %s", s.Name, snap, path)
	}
	key := "debian/" + snap.String() + "/" + s.Name + "/" + path
	b, cached := d.Cache.read(key)
	if !cached || check(b, want) != nil {
		var err error
		if b, err = d.Fetch.Fetch(ctx, d.dists(snap, s)+path); err != nil {
			return nil, fmt.Errorf("snapshot.debian.org didn't give %s's index for %s at %s: %w", s.Name, arch, snap, err)
		}
		if err := check(b, want); err != nil {
			return nil, fmt.Errorf("%s's index for %s at %s: %w", s.Name, arch, snap, err)
		}
		if err := d.Cache.write(key, b); err != nil {
			return nil, err
		}
	}
	r, err := xz.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("unpacking %s's index for %s: %w", s.Name, arch, err)
	}
	out, err := io.ReadAll(io.LimitReader(r, 512<<20))
	if err != nil {
		return nil, fmt.Errorf("unpacking %s's index for %s: %w", s.Name, arch, err)
	}
	return out, nil
}

func check(b []byte, want sum) error {
	h := sha256.Sum256(b)
	got := hex.EncodeToString(h[:])
	if got != want.SHA256 || int64(len(b)) != want.Size {
		return fmt.Errorf("the file is sha256 %s, %d bytes; InRelease says %s, %d bytes", got, len(b), want.SHA256, want.Size)
	}
	return nil
}

func VerifyInRelease(b []byte, keys openpgp.EntityList) ([]byte, error) {
	block, _ := clearsign.Decode(b)
	if block == nil {
		return nil, errors.New("it isn't a signed InRelease")
	}
	if _, err := block.VerifySignature(keys, nil); err != nil {
		return nil, fmt.Errorf("its signature doesn't check against Debian's keys: %w", err)
	}
	return block.Plaintext, nil
}

func parseRelease(text []byte) (map[string]string, map[string]sum) {
	fields := map[string]string{}
	sums := map[string]sum{}
	section := ""
	for _, l := range strings.Split(string(text), "\n") {
		l = strings.TrimRight(l, "\r")
		if l == "" {
			continue
		}
		if l[0] == ' ' {
			f := strings.Fields(l)
			if section != "SHA256" || len(f) != 3 {
				continue
			}
			size, err := strconv.ParseInt(f[1], 10, 64)
			if err == nil {
				sums[f[2]] = sum{SHA256: f[0], Size: size}
			}
			continue
		}
		k, v, _ := strings.Cut(l, ":")
		section = k
		fields[k] = strings.TrimSpace(v)
	}
	return fields, sums
}

type stanza struct {
	pkg, version, maintainer, filename, sha, desc string
	size                                          int64
	provides                                      []string
}

func (ix *DebianIndex) add(b []byte, s Suite, p tools.Platform, pool string) error {
	return eachStanza(b, func(st stanza) {
		if st.pkg == "" || st.filename == "" {
			return
		}
		e := ix.pkgs[st.pkg]
		if e == nil {
			e = &indexed{name: st.pkg}
			ix.pkgs[st.pkg] = e
		}
		have := &e.files[slot(p)]
		if have.Version != "" && CompareDebian(have.Version, st.version) >= 0 {
			return
		}
		*have = DebFile{Version: st.version, Suite: s.Name, URL: pool + st.filename, Size: st.size, SHA256: st.sha}
		e.desc, e.maintainer, e.provides = st.desc, ix.intern(st.maintainer), st.provides
	})
}

func eachStanza(b []byte, fn func(stanza)) error {
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
	var st stanza
	flush := func() {
		if st.pkg != "" {
			fn(st)
		}
		st = stanza{}
	}
	for sc.Scan() {
		l := sc.Text()
		if l == "" {
			flush()
			continue
		}
		if l[0] == ' ' || l[0] == '\t' {
			continue
		}
		k, v, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		v = strings.Clone(strings.TrimSpace(v))
		switch k {
		case "Package":
			st.pkg = v
		case "Version":
			st.version = v
		case "Maintainer":
			st.maintainer = v
		case "Filename":
			st.filename = v
		case "SHA256":
			st.sha = v
		case "Size":
			st.size, _ = strconv.ParseInt(v, 10, 64)
		case "Description":
			st.desc = v
		case "Provides":
			for _, name := range strings.Split(v, ",") {
				name, _, _ = strings.Cut(strings.TrimSpace(name), " ")
				if name != "" {
					st.provides = append(st.provides, name)
				}
			}
		}
	}
	flush()
	return sc.Err()
}
