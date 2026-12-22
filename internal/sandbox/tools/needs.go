package tools

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
)

type Need struct {
	Command string `json:"command"`
	Range   string `json:"range,omitempty"`
	For     string `json:"for,omitempty"`
}

type NpmFacts struct {
	Needs  []Need
	Script string
}

type NpmRegistry struct {
	Get  func(ctx context.Context, url string) (io.ReadCloser, error)
	Base string
}

const maxTarball = 64 << 20

func (r NpmRegistry) Facts(ctx context.Context, pkg, version string) (NpmFacts, error) {
	base := r.Base
	if base == "" {
		base = "https://registry.npmjs.org"
	}
	var meta struct {
		Name    string            `json:"name"`
		Bin     json.RawMessage   `json:"bin"`
		Engines json.RawMessage   `json:"engines"`
		Scripts map[string]string `json:"scripts"`
		Dist    struct {
			Tarball, Integrity string
		} `json:"dist"`
	}
	b, err := r.read(ctx, base+"/"+url.PathEscape(pkg)+"/"+url.PathEscape(version), 8<<20)
	if err != nil {
		return NpmFacts{}, err
	}
	if err := json.Unmarshal(b, &meta); err != nil {
		return NpmFacts{}, fmt.Errorf("reading %s %s from npm: %w", pkg, version, err)
	}
	var out NpmFacts
	for _, k := range []string{"preinstall", "install", "postinstall"} {
		if s := strings.TrimSpace(meta.Scripts[k]); s != "" {
			out.Script += k + ": " + s + "\n"
		}
	}
	out.Script = strings.TrimSuffix(out.Script, "\n")
	bins := npmBins(pkg, meta.Bin)
	if len(bins) == 0 {
		return out, nil
	}
	engines := map[string]string{}
	_ = json.Unmarshal(meta.Engines, &engines)
	if meta.Dist.Tarball == "" {
		return out, fmt.Errorf("npm names no file for %s %s", pkg, version)
	}
	tgz, err := r.read(ctx, meta.Dist.Tarball, maxTarball)
	if err != nil {
		return out, err
	}
	if err := checkIntegrity(tgz, meta.Dist.Integrity); err != nil {
		return out, fmt.Errorf("%s %s: %w", pkg, version, err)
	}
	first, err := firstLines(tgz, bins)
	if err != nil {
		return out, fmt.Errorf("reading %s %s: %w", pkg, version, err)
	}
	cmds := slices.Sorted(maps.Keys(bins))
	if i := slices.Index(cmds, path.Base(pkg)); i > 0 {
		cmds = append([]string{cmds[i]}, slices.Delete(cmds, i, i+1)...)
	}
	for _, cmd := range cmds {
		prog := interpreter(first[bins[cmd]])
		if prog == "" || slices.ContainsFunc(out.Needs, func(n Need) bool { return n.Command == prog }) {
			continue
		}
		out.Needs = append(out.Needs, Need{Command: prog, Range: engines[prog], For: cmd})
	}
	return out, nil
}

func (r NpmRegistry) read(ctx context.Context, addr string, limit int64) ([]byte, error) {
	if r.Get == nil {
		return nil, errors.New("no way to read npm's registry")
	}
	rc, err := r.Get(ctx, addr)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s is larger than %d MB: not read", addr, limit>>20)
	}
	return b, nil
}

func npmBins(pkg string, raw json.RawMessage) map[string]string {
	out := map[string]string{}
	var one string
	if json.Unmarshal(raw, &one) == nil && one != "" {
		out[path.Base(pkg)] = path.Clean(one)
		return out
	}
	var many map[string]string
	if json.Unmarshal(raw, &many) == nil {
		for k, v := range many {
			out[k] = path.Clean(v)
		}
	}
	return out
}

func checkIntegrity(b []byte, integrity string) error {
	for _, part := range strings.Fields(integrity) {
		want, ok := strings.CutPrefix(part, "sha512-")
		if !ok {
			continue
		}
		sum := sha512.Sum512(b)
		if base64.StdEncoding.EncodeToString(sum[:]) != want {
			return errors.New("npm's file doesn't match its sha512: not read")
		}
		return nil
	}
	return errors.New("npm gives no sha512 for its file: not read")
}

func firstLines(tgz []byte, bins map[string]string) (map[string]string, error) {
	want := map[string]bool{}
	for _, f := range bins {
		want[f] = true
	}
	gz, err := gzip.NewReader(bytes.NewReader(tgz))
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	tr := tar.NewReader(gz)
	for len(out) < len(want) {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		_, rel, ok := strings.Cut(path.Clean(h.Name), "/")
		if !ok || !want[rel] || h.Typeflag != tar.TypeReg {
			continue
		}
		line, _ := bufio.NewReader(io.LimitReader(tr, 512)).ReadString('\n')
		out[rel] = strings.TrimRight(line, "\r\n")
	}
	return out, nil
}

func interpreter(first string) string {
	rest, ok := strings.CutPrefix(first, "#!")
	if !ok {
		return ""
	}
	f := strings.Fields(rest)
	if len(f) == 0 {
		return ""
	}
	if path.Base(f[0]) != "env" {
		return path.Base(f[0])
	}
	for _, a := range f[1:] {
		if strings.HasPrefix(a, "-") || strings.Contains(a, "=") {
			continue
		}
		return path.Base(a)
	}
	return ""
}

func PickFor(command string) (Tool, bool) {
	for _, t := range Catalogue {
		if t.Name == command || slices.Contains(t.Also, command) {
			return t, true
		}
	}
	return Tool{}, false
}

func Satisfies(version, rng string) (ok, known bool) {
	v, good := semverOf(version)
	if !good {
		return false, false
	}
	for _, alt := range strings.Split(rng, "||") {
		fields := strings.Fields(strings.ReplaceAll(alt, ", ", " "))
		if len(fields) == 0 {
			return true, true
		}
		all := true
		for i := 0; i < len(fields); i++ {
			f := fields[i]
			if (f == ">=" || f == ">" || f == "<=" || f == "<" || f == "=") && i+1 < len(fields) {
				f += fields[i+1]
				i++
			}
			in, read := comparator(v, f)
			if !read {
				return false, false
			}
			all = all && in
		}
		if all {
			return true, true
		}
	}
	return false, true
}

func LowestAbove(version, rng string) string {
	v, good := semverOf(version)
	if !good {
		return ""
	}
	best, found := [3]int{}, false
	for _, alt := range strings.Split(rng, "||") {
		for _, f := range strings.Fields(alt) {
			f = strings.TrimLeft(f, "^~>=v ")
			b, ok := semverOf(f)
			if ok && cmp3(b, v) > 0 && (!found || cmp3(b, best) < 0) {
				best, found = b, true
			}
		}
	}
	if !found {
		return ""
	}
	use := strconv.Itoa(best[0])
	for i := 1; i < len(best) && best[i-1] == v[i-1]; i++ {
		use += "." + strconv.Itoa(best[i])
	}
	return use
}

func comparator(v [3]int, f string) (in, read bool) {
	op := ""
	for _, o := range []string{">=", "<=", ">", "<", "=", "^", "~"} {
		if strings.HasPrefix(f, o) {
			op, f = o, strings.TrimPrefix(f, o)
			break
		}
	}
	f = strings.TrimPrefix(f, "v")
	if f == "*" || f == "x" || f == "" {
		return true, true
	}
	parts := strings.Split(f, ".")
	wild := len(parts)
	for i, p := range parts {
		if p == "x" || p == "X" || p == "*" {
			wild = i
			break
		}
	}
	b, ok := semverOf(strings.Join(parts[:wild], "."))
	if !ok {
		return false, false
	}
	c := cmp3(v, b)
	switch op {
	case ">=":
		return c >= 0, true
	case ">":
		return c > 0, true
	case "<=":
		return c <= 0, true
	case "<":
		return c < 0, true
	case "^":
		switch {
		case b[0] > 0:
			return c >= 0 && v[0] == b[0], true
		case b[1] > 0:
			return c >= 0 && v[0] == 0 && v[1] == b[1], true
		}
		return c >= 0 && v[0] == 0 && v[1] == 0 && v[2] == b[2], true
	case "~":
		return c >= 0 && v[0] == b[0] && (wild < 2 || v[1] == b[1]), true
	}
	for i := 0; i < wild && i < 3; i++ {
		if v[i] != b[i] {
			return false, true
		}
	}
	return true, true
}

func semverOf(s string) (v [3]int, ok bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if s == "" {
		return v, false
	}
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) > 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

func cmp3(a, b [3]int) int {
	for i := range a {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}
