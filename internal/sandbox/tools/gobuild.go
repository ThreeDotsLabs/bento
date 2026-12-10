package tools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

func goBuildDir(name, version string) string {
	return path.Join(".bento-go-build", storeName(name)+"@"+version)
}

func goBuildFiles(lock Lock, names []string) map[string]string {
	var out map[string]string
	for _, n := range names {
		e, ok := lock[n]
		if !ok || !IsGo(n) || e.GoMod == nil || CheckGoMod(n, e) != nil {
			continue
		}
		g := e.GoMod
		v := "v" + e.Version
		goLine := ""
		if g.Go != "" {
			goLine = "\ngo " + g.Go + "\n"
		}
		if out == nil {
			out = map[string]string{}
		}
		dir := goBuildDir(n, e.Version)
		out[dir+"/go.mod"] = "module bento.build/tool\n" + goLine + "\nrequire " + g.Module + " " + v + "\n"
		out[dir+"/go.sum"] = g.Module + " " + v + " " + g.Sum + "\n" + g.Module + " " + v + "/go.mod " + g.ModSum + "\n" + g.GoSum
	}
	return out
}

func goBuildLines(store string, lock Lock, names []string) string {
	gt, _ := Find("go")
	g, hasGo := lock["go"]
	var b strings.Builder
	for _, n := range names {
		e, ok := lock[n]
		if !ok || !hasGo || !IsGo(n) || e.GoMod == nil || CheckGoMod(n, e) != nil {
			continue
		}
		t, _ := ToolIn(lock, n)
		goBin := path.Join(gt.InstallDir(store, g.Version), "bin", "go")
		fmt.Fprintf(&b, "%s %s %s %s %s\n", t.InstallDir(store, e.Version), goBin, GoPackage(n), GoCommand(n), goBuildDir(n, e.Version))
	}
	return b.String()
}

func withGo(lock Lock, names []string) []string {
	if _, ok := lock["go"]; !ok {
		return names
	}
	needs := false
	for _, n := range names {
		if n == "go" {
			return names
		}
		needs = needs || IsGo(n)
	}
	if !needs {
		return names
	}
	return append([]string{"go"}, names...)
}

const GoBuildScript = `
mkdir -p "$BENTO_GO_WORK"
printf '%s\n' "${BENTO_GO_BUILDS:-}" | while read -r d g p c m; do
  [ -n "$d" ] || continue
  rm -rf "$d.part"
  mkdir -p "$d.part"
  o="$BENTO_GO_WORK/build.log"
  if ! ( cd "$m" && env GOFLAGS="-mod=readonly -modcacherw" GOTOOLCHAIN=local GOPROXY=https://proxy.golang.org GOSUMDB=sum.golang.org GONOSUMDB= GONOSUMCHECK= GOPRIVATE= GONOPROXY= GOINSECURE= GOWORK=off GOENV=off GOPATH="$BENTO_GO_WORK/path" GOCACHE="$BENTO_GO_WORK/cache" "$g" build -trimpath -o "$d.part/$c" "$p" ) >"$o" 2>&1; then
    cat "$o" >&2
    rm -rf "$d.part"
    l="$(grep -m1 'checksum mismatch' "$o" || grep '^go: ' "$o" | grep -v '^go: downloading' | tail -n1 || true)"
    [ -n "$l" ] || l="$(grep -v '^[[:space:]]*$' "$o" | tail -n1 || true)"
    echo "go: building $c: ${l#go: }" >&2
    exit 1
  fi
  s="$( (sha256sum "$d.part/$c" 2>/dev/null || shasum -a 256 "$d.part/$c") | cut -d' ' -f1)"
  printf 'sha256:%s' "$s" > "$d.part/$c.sha256"
  rm -rf "$d"
  mv "$d.part" "$d"
done
`

func (m Mise) buildGo(ctx context.Context, dir, store string, lock Lock, names []string) error {
	lines := goBuildLines(store, lock, names)
	if lines == "" {
		return nil
	}
	home, _ := m.Files.UserHomeDir()
	env := []string{
		"HOME=" + home,
		"PATH=/usr/bin:/bin:/usr/sbin:/sbin",
		"BENTO_GO_BUILDS=" + lines,
		"BENTO_GO_WORK=" + filepath.Join(m.Work, "go"),
	}
	out, stderr, err := m.Run(ctx, "/bin/sh", dir, env, []string{"-c", "set -eu\n" + GoBuildScript})
	if err != nil {
		return MiseFailed{Args: []string{"go", "build"}, Output: keepEnd(string(out) + string(stderr)), Err: err}
	}
	return nil
}

func builtIntact(fsys files.FS, bin string) bool {
	b, err := fsys.ReadFile(bin)
	if err != nil {
		return false
	}
	kept, err := fsys.ReadFile(bin + ".sha256")
	if err != nil {
		return false
	}
	s := sha256.Sum256(b)
	return string(kept) == "sha256:"+hex.EncodeToString(s[:])
}
