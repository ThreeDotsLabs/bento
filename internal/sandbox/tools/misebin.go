package tools

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/release"
)

type MiseRelease struct {
	Version string
	Base    string
	Sums    map[Platform]string
}

var Pinned = MiseRelease{
	Version: "2026.10.25",
	Base:    "https://github.com/jdx/mise/releases/download",
	Sums: map[Platform]string{
		LinuxArm64: "8584bd9a7e80ab46f20abcfaf6d0b9a1bd216fbaa8ba00c58a8814b47a565346",
		LinuxX64:   "1bcb291396a002cb61d9094dbb0d06474abc3df4d1ab4e1fdf59dc669ca73506",
		MacArm64:   "774236e3247e48d78078c0bce79e5327d4e4479f1a94c8487827f178197ee39b",
	},
}

func (r MiseRelease) asset(p Platform) string {
	name := string(p)
	if strings.HasPrefix(name, "linux-") {
		name += "-musl"
	}
	return "mise-v" + r.Version + "-" + name + ".tar.gz"
}

func (r MiseRelease) URL(p Platform) string {
	return r.Base + "/v" + r.Version + "/" + r.asset(p)
}

func (r MiseRelease) Ensure(fsys files.FS, ctx context.Context, client *http.Client, dir string, p Platform) (string, error) {
	bin := filepath.Join(dir, r.Version, string(p), "mise")
	if st, err := fsys.Stat(bin); err == nil && st.Mode()&0o100 != 0 {
		return bin, nil
	}
	want, ok := r.Sums[p]
	if !ok {
		return "", fmt.Errorf("bento's mise %s has no build for %s", r.Version, p)
	}
	what := "mise " + r.Version
	if err := fsys.MkdirAll(dir, 0o755); err != nil {
		return "", release.NotKept(what, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.URL(p), nil)
	if err != nil {
		return "", err
	}
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("%s didn't download. %w", what, release.Unreached{Host: req.URL.Hostname(), Err: err})
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s didn't download. %w", what, release.Read(resp))
	}
	tmp, err := fsys.CreateTemp(dir, "mise-*.tar.gz")
	if err != nil {
		return "", release.NotKept(what, err)
	}
	defer fsys.Remove(tmp.Name())
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, h), resp.Body); err != nil {
		tmp.Close()
		return "", release.Downloaded(what, err)
	}
	if err := tmp.Close(); err != nil {
		return "", release.NotKept(what, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return "", fmt.Errorf("mise %s for %s doesn't match its checksum, so bento didn't use it.", r.Version, p)
	}
	if err := fsys.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		return "", release.NotKept(what, err)
	}
	if err := extractMise(fsys, tmp.Name(), bin, what); err != nil {
		fsys.RemoveAll(filepath.Dir(bin))
		return "", err
	}
	return bin, nil
}

func extractMise(fsys files.FS, tarball, bin, what string) error {
	f, err := fsys.Open(tarball)
	if err != nil {
		return release.NotKept(what, err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return release.NotUnpacked(what, err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return errors.New("mise's download has no mise/bin/mise")
		}
		if err != nil {
			return release.NotUnpacked(what, err)
		}
		if h.Name != "mise/bin/mise" || h.Typeflag != tar.TypeReg {
			continue
		}
		part := bin + ".part"
		out, err := fsys.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			return release.NotKept(what, err)
		}
		if _, err := io.Copy(out, tr); err != nil {
			out.Close()
			fsys.Remove(part)
			return release.Unpacked(what, err)
		}
		if err := out.Close(); err != nil {
			return release.NotKept(what, err)
		}
		return release.NotKept(what, fsys.Rename(part, bin))
	}
}

const sumsDir = ".bento-sums"

func SumFile(store, name, version string) string {
	return store + "/" + sumsDir + "/" + storeName(name) + "@" + version
}

func (e Entry) Sum(p Platform) string {
	if e.Graph != nil {
		return e.Graph.Digest
	}
	if e.GoMod != nil {
		return e.GoMod.Sum
	}
	if f, ok := e.Files[p]; ok && f.Checksum != "" {
		return f.Checksum
	}
	return "-"
}

func sumLines(lock Lock, names []string, p Platform) string {
	var b strings.Builder
	for _, n := range names {
		if e, ok := lock[n]; ok {
			fmt.Fprintf(&b, "%s@%s %s\n", storeName(n), e.Version, e.Sum(p))
		}
	}
	return b.String()
}

func installDirs(store string, lock Lock, names []string) []string {
	var out []string
	for _, n := range names {
		e, locked := lock[n]
		t, ok := ToolOf(n, e)
		if ok && locked && !IsGo(n) {
			out = append(out, t.InstallDir(store, e.Version))
		}
	}
	return out
}

const StoreDir = "/opt/bento/tools"

const containerScript = `set -eu
umask 022
K="` + StoreDir + `/.mise/$BENTO_MISE_VERSION/mise.tar.gz"
mkdir -p /tmp/bento-mise "$(dirname "$K")"
cp "$K" /tmp/bento-mise/mise.tar.gz 2>/dev/null || true
if ! echo "$BENTO_MISE_SHA256  /tmp/bento-mise/mise.tar.gz" | sha256sum -c - >/dev/null 2>&1; then
  curl -fsSL -o /tmp/bento-mise/mise.tar.gz "$BENTO_MISE_URL"
  if ! echo "$BENTO_MISE_SHA256  /tmp/bento-mise/mise.tar.gz" | sha256sum -c - >/dev/null 2>&1; then
    echo "mise $BENTO_MISE_VERSION doesn't match its checksum: not used" >&2
    rm -f /tmp/bento-mise/mise.tar.gz
    exit 3
  fi
  cp /tmp/bento-mise/mise.tar.gz "$K.part"
  mv "$K.part" "$K"
fi
rm -f "` + StoreDir + `/.mise/$BENTO_MISE_VERSION/mise"
tar -xzf /tmp/bento-mise/mise.tar.gz -C /tmp/bento-mise mise/bin/mise
M=/tmp/bento-mise/mise/bin/mise
mkdir -p /tmp/bento-tools "$MISE_CONFIG_DIR"
cd /tmp/bento-tools
printf '%s' "$BENTO_MISE_TOML" > mise.toml
printf '%s' "$BENTO_MISE_LOCK" > mise.lock
if [ -n "${BENTO_MISE_SIDE:-}" ]; then
  # An npm tool's graph, the files mise.lock holds its install to.
  printf '%s' "$BENTO_MISE_SIDE" | base64 -d | tar -xzf -
fi
F=""
for d in $BENTO_DIRS; do
  if [ -d "$d" ]; then
    F="--force"
    # mise removes a version whose forced download doesn't match: the
    # copy that was there comes back (tools-catalogue R1).
    rm -rf "$d.bento-old" && cp -a "$d" "$d.bento-old"
  fi
done
if ! "$M" install --locked $F; then
  for d in $BENTO_DIRS; do
    if [ -d "$d.bento-old" ] && [ ! -d "$d" ]; then mv "$d.bento-old" "$d"; fi
  done
  exit 1
fi
for d in $BENTO_DIRS; do rm -rf "$d.bento-old"; done
# Go tools are built with the store's Go, held to their frozen sums.
BENTO_GO_WORK=/tmp/bento-go
` + GoBuildScript + `# mise names an npm tool's folder after a hash of its own: bento links
# each where a start looks for it.
printf '%s\n' "${BENTO_NPM_LINKS:-}" | while read -r k l; do
  [ -n "$k" ] || continue
  d="$("$M" where "$k")"
  mkdir -p "$(dirname "$l")"
  ln -sfn "$d" "$l"
done
mkdir -p "` + StoreDir + `/` + sumsDir + `"
printf '%s\n' "$BENTO_SUMS" | while read -r n s; do
  [ -n "$n" ] || continue
  printf '%s' "$s" > "` + StoreDir + `/` + sumsDir + `/$n.part"
  mv "` + StoreDir + `/` + sumsDir + `/$n.part" "` + StoreDir + `/` + sumsDir + `/$n"
done
`

func (r MiseRelease) ContainerInstall(lock Lock, names []string, p Platform) (script string, env []string) {
	conf, lk, side := InstallFiles(lock, names, p)
	env = []string{
		"BENTO_MISE_VERSION=" + r.Version,
		"BENTO_MISE_URL=" + r.URL(p),
		"BENTO_MISE_SHA256=" + r.Sums[p],
		"BENTO_MISE_TOML=" + string(conf),
		"BENTO_MISE_LOCK=" + string(lk),
		"BENTO_MISE_SIDE=" + packFiles(side),
		"BENTO_NPM_LINKS=" + npmLinkLines(StoreDir, lock, names),
		"BENTO_GO_BUILDS=" + goBuildLines(StoreDir, lock, names),
		"BENTO_DIRS=" + strings.Join(installDirs(StoreDir, lock, names), " "),
		"BENTO_SUMS=" + sumLines(lock, names, p),
		"MISE_DATA_DIR=" + StoreDir,
		"MISE_CACHE_DIR=/tmp/bento-mise-cache",
		"MISE_CONFIG_DIR=/tmp/bento-mise-config",
		"MISE_GLOBAL_CONFIG_FILE=/tmp/bento-mise-config/config.toml",
		"MISE_STATE_DIR=/tmp/bento-mise-state",
		"MISE_TRUSTED_CONFIG_PATHS=/tmp/bento-tools",
		"MISE_YES=1",
		"MISE_OVERRIDE_TOOL_VERSIONS_FILENAMES=none",
		"MISE_IDIOMATIC_VERSION_FILE_ENABLE_TOOLS=",
		"MISE_DISABLE_BACKENDS=asdf,vfox",
	}
	env = append(env, lockedChecks...)
	return containerScript, append(env, installEnvOf(StoreDir, names)...)
}

var lockedChecks = []string{
	"MISE_USE_VERSIONS_HOST=false",
	"MISE_GITHUB_ATTESTATIONS=false",
	"MISE_PYTHON_GITHUB_ATTESTATIONS=false",
	"MISE_SLSA=false",
	"MISE_GITHUB_GITHUB_ATTESTATIONS=false",
	"MISE_GITHUB_SLSA=false",
	"MISE_AQUA_GITHUB_ATTESTATIONS=false",
	"MISE_AQUA_SLSA=false",
	"MISE_AQUA_COSIGN=false",
	"MISE_AQUA_MINISIGN=false",
}

func ContainerMissing(lock Lock, names []string, p Platform) string {
	return storeProbe(StoreDir, lock, names, p)
}

func storeProbe(store string, lock Lock, names []string, p Platform) string {
	var b strings.Builder
	for _, n := range names {
		e, locked := lock[n]
		t, ok := ToolIn(lock, n)
		if !ok || !locked {
			continue
		}
		sum := SumFile(store, n, e.Version)
		fmt.Fprintf(&b, "if [ ! -d %q ]; then echo %s; elif [ ! -f %q ]; then echo 'unverified %s'; elif [ \"$(cat %q)\" != %q ]; then echo \"differs %s $(cat %q)\"",
			t.InstallDir(store, e.Version), n, sum, n, sum, e.Sum(p), n, sum)
		if e.GoMod != nil && IsGo(n) {
			bin := path.Join(t.InstallDir(store, e.Version), GoCommand(n))
			fmt.Fprintf(&b, "; elif [ \"$(cat %q 2>/dev/null)\" != \"sha256:$(sha256sum %q | cut -d' ' -f1)\" ]; then echo 'changed %s'", bin+".sha256", bin, n)
		}
		b.WriteString("; fi\n")
	}
	return b.String()
}
