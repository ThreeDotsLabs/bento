package tools

import (
	"regexp"
	"slices"
	"strings"
)

type Assets struct {
	Files   map[Platform]string
	Missing []Platform
	LeftOut []string
	Why     string
}

var (
	osWords = map[string][]string{
		"linux":  {"linux"},
		"darwin": {"darwin", "macos", "apple-darwin", "osx", "mac"},
	}
	archWords = map[string][]string{
		"arm64": {"arm64", "aarch64", "arm"},
		"x64":   {"x64", "amd64", "x86_64", "x86-64"},
	}
	notATool = regexp.MustCompile(`(?i)(\.(deb|rpm|apk|msi|exe|pkg|dmg|sha256|sha512|sig|asc|pem|sbom|json|txt|intoto\.jsonl)$|checksums?)`)
	musl     = regexp.MustCompile(`(?i)musl`)
)

func platformOf(name string) (Platform, bool) {
	words := splitWords(strings.ToLower(name))
	has := func(ws []string) bool {
		return slices.ContainsFunc(ws, func(w string) bool {
			return slices.Contains(words, w) || strings.Contains(strings.ToLower(name), "-"+w+"-")
		})
	}
	arch := ""
	switch {
	case has(archWords["arm64"]):
		arch = "arm64"
	case has(archWords["x64"]):
		arch = "x64"
	}
	switch {
	case has(osWords["linux"]) && arch != "":
		return Platform("linux-" + arch), true
	case has(osWords["darwin"]) && arch == "arm64":
		return MacArm64, true
	}
	return "", false
}

func splitWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' || r == '.' })
}

func MatchAssets(names []string) Assets {
	a := Assets{Files: map[Platform]string{}}
	glibc := false
	for _, n := range names {
		if notATool.MatchString(n) {
			a.LeftOut = append(a.LeftOut, n)
			continue
		}
		p, ok := platformOf(n)
		if !ok {
			a.LeftOut = append(a.LeftOut, n)
			continue
		}
		cur, had := a.Files[p]
		switch {
		case !had:
			a.Files[p] = n
		case musl.MatchString(cur) && !musl.MatchString(n), musl.MatchString(cur) == musl.MatchString(n) && len(n) < len(cur):
			a.LeftOut = append(a.LeftOut, cur)
			a.Files[p] = n
		default:
			a.LeftOut = append(a.LeftOut, n)
		}
	}
	for _, p := range Platforms {
		f, ok := a.Files[p]
		if !ok {
			a.Missing = append(a.Missing, p)
			continue
		}
		if p != MacArm64 && !musl.MatchString(f) {
			glibc = true
		}
	}
	if glibc {
		a.Why = "picked for Debian 13 (glibc)"
	}
	slices.Sort(a.LeftOut)
	return a
}

type Pattern struct {
	Text     string
	Version  string
	Platform Platform
	arch     string
}

var versionRe = regexp.MustCompile(`v?(\d+\.\d+(?:\.\d+)*)`)

func FindPattern(addr string) (Pattern, bool) {
	file := addr[strings.LastIndex(addr, "/")+1:]
	p, ok := platformOf(file)
	if !ok {
		return Pattern{}, false
	}
	m := versionRe.FindStringSubmatchIndex(addr)
	if m == nil {
		return Pattern{}, false
	}
	version := addr[m[2]:m[3]]
	text := strings.ReplaceAll(addr, version, "{{version}}")
	arch := ""
	for _, w := range archWords[archOf(p)] {
		if i := strings.LastIndex(strings.ToLower(text), w); i >= 0 && (arch == "" || len(w) > len(arch)) {
			arch = w
		}
	}
	if arch == "" {
		return Pattern{}, false
	}
	i := strings.LastIndex(strings.ToLower(text), arch)
	text = text[:i] + "{{arch}}" + text[i+len(arch):]
	return Pattern{Text: text, Version: version, Platform: p, arch: arch}, true
}

func archOf(p Platform) string {
	return string(p)[strings.LastIndex(string(p), "-")+1:]
}

func (pt Pattern) Candidates(p Platform, version string) []string {
	var out []string
	for _, w := range archWords[archOf(p)] {
		u := strings.ReplaceAll(pt.Text, "{{version}}", version)
		u = strings.ReplaceAll(u, "{{arch}}", w)
		if !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	if strings.HasPrefix(string(p), "macos") {
		var mac []string
		for _, u := range out {
			mac = append(mac, strings.Replace(u, "linux", "darwin", 1))
		}
		out = mac
	}
	return out
}
