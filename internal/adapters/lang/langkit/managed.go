package langkit

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

type Managed struct {
	Name   string
	Pinned string
}

func (m Managed) Dir(dataDir, version string) string {
	return filepath.Join(dataDir, "lsp", m.Name+"_"+version)
}

func (m Managed) Installed(fsys files.FS, dataDir string) []string {
	entries, _ := fsys.ReadDir(filepath.Join(dataDir, "lsp"))
	var out []string
	for _, e := range entries {
		v, ok := strings.CutPrefix(e.Name(), m.Name+"_")
		if !ok || v == "" || !e.IsDir() || strings.HasSuffix(v, ".part") {
			continue
		}
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if pi, pj := out[i] == m.Pinned, out[j] == m.Pinned; pi != pj {
			return pi
		}
		return CompareVersions(out[i], out[j]) > 0
	})
	return out
}

func (m Managed) Newer(version string) string {
	if CompareVersions(m.Pinned, version) > 0 {
		return m.Pinned
	}
	return ""
}

func (m Managed) Candidates(env server.Env, file func(dir, version string) string) []Candidate {
	if env.DataDir == "" {
		return nil
	}
	var out []Candidate
	for _, v := range m.Installed(env.Files, env.DataDir) {
		out = append(out, Candidate{Path: file(m.Dir(env.DataDir, v), v), Managed: true, Newer: m.Newer(v)})
	}
	return out
}

func (m Managed) Find(env server.Env, has func(dir, version string) bool) (version, dir string, ok bool) {
	if env.DataDir == "" {
		return "", "", false
	}
	for _, v := range m.Installed(env.Files, env.DataDir) {
		if dir := m.Dir(env.DataDir, v); has(dir, v) {
			return v, dir, true
		}
	}
	return "", "", false
}

func (m Managed) Prune(env server.Env, progress func(string)) {
	for _, v := range m.Installed(env.Files, env.DataDir) {
		if v == m.Pinned {
			continue
		}
		if err := env.Files.RemoveAll(m.Dir(env.DataDir, v)); err != nil && progress != nil {
			progress("couldn't remove the older " + m.Name + " " + v + ": " + err.Error())
		}
	}
}

func CompareVersions(a, b string) int {
	x, y := numbers(a), numbers(b)
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] != y[i] {
			if x[i] < y[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(x) < len(y):
		return -1
	case len(x) > len(y):
		return 1
	}
	return 0
}

func numbers(v string) []int {
	var out []int
	for _, f := range strings.FieldsFunc(v, func(r rune) bool { return r < '0' || r > '9' }) {
		n, err := strconv.Atoi(f)
		if err != nil {
			continue
		}
		out = append(out, n)
	}
	return out
}
