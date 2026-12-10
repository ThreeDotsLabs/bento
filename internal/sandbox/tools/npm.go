package tools

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"path"
	"regexp"
	"sort"
	"strings"
)

const npmPrefix = "npm:"

var npmName = regexp.MustCompile(`^(@[A-Za-z0-9][A-Za-z0-9._-]*/)?[A-Za-z0-9][A-Za-z0-9._-]*$`)

func IsNpm(name string) bool {
	pkg, ok := strings.CutPrefix(name, npmPrefix)
	return ok && npmName.MatchString(pkg)
}

func FromNpm(name string, e Entry) bool {
	return e.Own == nil && (IsNpm(name) || IsNpm(e.Backend))
}

func NpmPackage(name string, e Entry) string {
	if IsNpm(e.Backend) {
		return strings.TrimPrefix(e.Backend, npmPrefix)
	}
	return strings.TrimPrefix(name, npmPrefix)
}

type Graph struct {
	Digest   string `json:"digest"`
	Manifest string `json:"manifest"`
	Lock     string `json:"lock"`
	Needs    []Need `json:"needs,omitempty"`
	Script   string `json:"script,omitempty"`
	Unread   string `json:"unread,omitempty"`
}

const npmLinks = ".bento-npm"

func NpmTool(name string, e Entry) Tool {
	t := Tool{Name: name, MiseKey: name, Title: name, Bins: []string{"node_modules/.bin"}}
	if e.Version != "" {
		t.Link = path.Join(npmLinks, storeName(name)+"@"+e.Version+"-"+graphID(e.Graph))
	}
	return t
}

func graphID(g *Graph) string {
	if g == nil {
		return "nograph"
	}
	d := strings.TrimPrefix(g.Digest, "sha256:")
	if len(d) > 12 {
		d = d[:12]
	}
	return d
}

func storeName(name string) string {
	return strings.NewReplacer("/", "+", ":", "-").Replace(name)
}

func kebab(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func graphDir(name, version string) string {
	return path.Join(".mise", "locks", kebab(name), version)
}

func withNode(lock Lock, names []string) []string {
	if _, ok := lock["node"]; !ok {
		return names
	}
	npm := false
	for _, n := range names {
		if n == "node" {
			return names
		}
		npm = npm || FromNpm(n, lock[n])
	}
	if !npm {
		return names
	}
	return append([]string{"node"}, names...)
}

func npmLinkLines(store string, lock Lock, names []string) string {
	var b strings.Builder
	for _, n := range names {
		e, ok := lock[n]
		if !ok || !FromNpm(n, e) {
			continue
		}
		t := NpmTool(n, e)
		b.WriteString(t.miseArg(e.Version) + " " + t.InstallDir(store, e.Version) + "\n")
	}
	return b.String()
}

func packFiles(side map[string]string) string {
	if len(side) == 0 {
		return ""
	}
	names := make([]string, 0, len(side))
	for n := range side {
		names = append(names, n)
	}
	sort.Strings(names)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, n := range names {
		body := side[n]
		_ = tw.WriteHeader(&tar.Header{Name: n, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte(body))
	}
	_ = tw.Close()
	_ = gz.Close()
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func InstallScriptAsk(name string, e Entry) string {
	if !FromNpm(name, e) || e.Graph == nil || e.Graph.Script == "" {
		return ""
	}
	return strings.ReplaceAll(e.Graph.Script, "\n", "; ") + "  # " + name + " " + e.Version + "'s own install script, its files frozen " + graphID(e.Graph)
}
