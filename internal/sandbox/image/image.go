package image

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
)

//go:embed Dockerfile
var dockerfile []byte

const (
	Repository         = "bento/sandbox"
	PackagesRepository = "bento/sandbox-packages"
)

func Tag() string {
	sum := sha256.Sum256(dockerfile)
	return Repository + ":" + hex.EncodeToString(sum[:])[:12]
}

func Dockerfile() string { return string(dockerfile) }

func Context() io.Reader { return contextOf(dockerfile) }

func contextOf(df []byte) io.Reader {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	_ = tw.WriteHeader(&tar.Header{Name: "Dockerfile", Mode: 0o644, Size: int64(len(df))})
	_, _ = tw.Write(df)
	_ = tw.Close()
	return &buf
}

func Base() string {
	for _, line := range strings.Split(string(dockerfile), "\n") {
		if from, ok := strings.CutPrefix(line, "FROM "); ok {
			return strings.TrimSpace(from)
		}
	}
	return ""
}

type Part struct {
	Packages, Why string
}

func Floor() []Part {
	var out []Part
	in := false
	for _, line := range strings.Split(string(dockerfile), "\n") {
		switch {
		case strings.HasPrefix(line, "# What stays"):
			in = true
		case in && strings.HasPrefix(line, "#   "):
			text := strings.TrimSpace(strings.TrimPrefix(line, "#"))
			i := strings.Index(text, "  ")
			if i < 0 {
				continue
			}
			out = append(out, Part{Packages: strings.TrimSpace(text[:i]), Why: strings.TrimSpace(text[i:])})
		case in:
			return out
		}
	}
	return out
}

func packages(list []string) []string {
	out := slices.Clone(list)
	slices.Sort(out)
	return slices.Compact(out)
}

func PackagesDockerfile(base string, list []string) string {
	return "FROM " + base + "\n" +
		"USER root\n" +
		"RUN apt-get update \\\n" +
		" && apt-get install -y --no-install-recommends " + strings.Join(packages(list), " ") + " \\\n" +
		" && rm -rf /var/lib/apt/lists/*\n" +
		"USER agent\n"
}

func PackagesTag(base string, list []string) string {
	sum := sha256.Sum256([]byte(base + "\n" + strings.Join(packages(list), "\n")))
	return PackagesRepository + ":" + hex.EncodeToString(sum[:])[:12]
}

func PackagesContext(base string, list []string) io.Reader {
	return contextOf([]byte(PackagesDockerfile(base, list)))
}

func FrozenPackagesDockerfile(base string, fp core.FrozenPackages) string {
	var sums strings.Builder
	for _, name := range slices.Sorted(maps.Keys(fp.Packages)) {
		p := fp.Packages[name]
		file := name + "_" + strings.ReplaceAll(p.Version, ":", "%3a") + "_"
		fmt.Fprintf(&sums, "if [ \"$(dpkg-query -W -f='${db:Status-Abbrev}${Version}' %s 2>/dev/null)\" != 'ii %s' ]; then ", name, p.Version)
		if sum, ok := fp.Packages[name].SHA256["all"]; ok {
			fmt.Fprintf(&sums, "echo '%s  %sall.deb'; fi; ", sum, file)
			continue
		}
		fmt.Fprintf(&sums, "case \"$A\" in ")
		for _, arch := range slices.Sorted(maps.Keys(p.SHA256)) {
			fmt.Fprintf(&sums, "%s) echo '%s  %s%s.deb';; ", arch, p.SHA256[arch], file, arch)
		}
		fmt.Fprintf(&sums, "*) echo 'no checksum of %s for '\"$A\" >&2; exit 4;; esac; fi; ", name)
	}
	var pins []string
	for _, name := range slices.Sorted(maps.Keys(fp.Packages)) {
		pins = append(pins, name+"="+fp.Packages[name].Version)
	}
	at := "https://snapshot.debian.org/archive/"
	return "FROM " + base + "\n" +
		"USER root\n" +
		"RUN rm -f /etc/apt/sources.list.d/debian.sources /etc/apt/sources.list \\\n" +
		" && printf '%s\\n' " +
		"'deb [check-valid-until=no] " + at + "debian/" + fp.Snapshot + " trixie main' " +
		"'deb [check-valid-until=no] " + at + "debian/" + fp.Snapshot + " trixie-updates main' " +
		"'deb [check-valid-until=no] " + at + "debian-security/" + fp.Snapshot + " trixie-security main' " +
		"> /etc/apt/sources.list.d/bento-snapshot.list \\\n" +
		" && apt-get update \\\n" +
		" && apt-get install -y --no-install-recommends --download-only " + strings.Join(pins, " ") + " \\\n" +
		" && cd /var/cache/apt/archives && A=$(dpkg --print-architecture) \\\n" +
		" && { " + sums.String() + "} > /tmp/bento-sums && { [ ! -s /tmp/bento-sums ] || sha256sum -c /tmp/bento-sums; } \\\n" +
		" && apt-get install -y --no-install-recommends " + strings.Join(pins, " ") + " \\\n" +
		" && rm -rf /var/lib/apt/lists/* /var/cache/apt/archives/*.deb /tmp/bento-sums\n" +
		"USER agent\n"
}

func FrozenPackagesTag(base string, fp core.FrozenPackages) string {
	sum := sha256.Sum256([]byte(FrozenPackagesDockerfile(base, fp)))
	return PackagesRepository + ":" + hex.EncodeToString(sum[:])[:12]
}

func FrozenPackagesContext(base string, fp core.FrozenPackages) io.Reader {
	return contextOf([]byte(FrozenPackagesDockerfile(base, fp)))
}

//go:embed commands.txt
var commands string

func Commands() map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(commands, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			out[line] = true
		}
	}
	return out
}

type Link struct{ Path, Target string }

func WithLinks(df, base string, links []Link) string {
	if len(links) == 0 {
		return df
	}
	if df == "" {
		df = "FROM " + base + "\nUSER root\nUSER agent\n"
	}
	var b strings.Builder
	b.WriteString("RUN set -e")
	for _, l := range links {
		fmt.Fprintf(&b, " \\\n && if [ -e '%s' ] || [ -L '%s' ]; then echo \"Also at: %s is already in the image ($(ls -ld '%s')): pick another path\" >&2; exit 5; fi", l.Path, l.Path, l.Path, l.Path)
		fmt.Fprintf(&b, " \\\n && mkdir -p '%s' && ln -s '%s' '%s'", path.Dir(l.Path), l.Target, l.Path)
	}
	b.WriteString("\n")
	i := strings.LastIndex(df, "USER agent\n")
	return df[:i] + b.String() + df[i:]
}

func LayerTag(df string) string {
	sum := sha256.Sum256([]byte(df))
	return PackagesRepository + ":" + hex.EncodeToString(sum[:])[:12]
}

func ContextOf(df []byte) io.Reader { return contextOf(df) }
