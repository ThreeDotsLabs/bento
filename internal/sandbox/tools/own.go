package tools

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/release"
)

func ToolOf(name string, e Entry) (Tool, bool) {
	if FromNpm(name, e) {
		return NpmTool(name, e), true
	}
	if IsGo(name) && e.Own == nil {
		return GoTool(name, e, ""), true
	}
	if e.Own == nil {
		if t, ok := Find(name); ok || !FromRegistry(name, e) {
			return t, ok
		}
		return RegistryTool(name), true
	}
	id := name + "-" + filesID(e)
	bins := []string{"."}
	if e.Own.BinPath != "" {
		bins = []string{e.Own.BinPath}
	}
	return Tool{Name: "http-" + id, MiseKey: "http:" + id, Title: name, Bins: bins}, true
}

func RegistryTool(name string) Tool {
	return Tool{Name: name, Title: name, Bins: []string{".", "bin"}}
}

func FromRegistry(name string, e Entry) bool {
	if e.Own != nil || e.Backend == "" || IsNpm(name) {
		return false
	}
	_, pick := Find(name)
	return !pick
}

func filesID(e Entry) string {
	ps := make([]string, 0, len(e.Files))
	for p, f := range e.Files {
		ps = append(ps, string(p)+" "+f.Checksum)
	}
	sort.Strings(ps)
	sum := sha256.Sum256([]byte(strings.Join(ps, "\n")))
	return hex.EncodeToString(sum[:])[:8]
}

func (t Tool) miseKey() string {
	if t.MiseKey != "" {
		return t.MiseKey
	}
	return t.Name
}

func ownConf(t Tool, e Entry) string {
	var b strings.Builder
	key := tomlKey(t.miseKey())
	b.WriteString("\n[tools." + key + "]\n")
	b.WriteString("version = " + tomlString(e.Version) + "\n")
	b.WriteString("strip_components = " + itoa(e.Own.Strip) + "\n")
	if e.Own.Bin != "" {
		b.WriteString("bin = " + tomlString(e.Own.Bin) + "\n")
	}
	if e.Own.BinPath != "" {
		b.WriteString("bin_path = " + tomlString(e.Own.BinPath) + "\n")
	}
	if e.Own.SignIn != "" {
		hname, scheme := SignInHeader(*e.Own)
		value := "{{ env." + SignInEnv(t.Title) + " }}"
		if scheme != "" {
			value = scheme + " " + value
		}
		b.WriteString("headers = { " + tomlString(hname) + " = " + tomlString(value) + " }\n")
	}
	b.WriteString("\n[tools." + key + ".platforms]\n")
	for _, p := range sortedPlatforms(e.Files) {
		b.WriteString(tomlKey(string(p)) + " = { url = " + tomlString(e.Files[p].URL) + " }\n")
	}
	return b.String()
}

func ownOf(ft core.FrozenTool) *core.OwnTool {
	if ft.Own == nil {
		return nil
	}
	o := *ft.Own
	return &o
}

func SignInHeader(o core.OwnTool) (name, scheme string) {
	h := o.Header
	if h == "" {
		h = "Authorization: Bearer"
	}
	name, scheme, _ = strings.Cut(h, ":")
	return strings.TrimSpace(name), strings.TrimSpace(scheme)
}

func NotGitHub(e Entry) string {
	for _, p := range sortedPlatforms(e.Files) {
		if u := e.Files[p].URL; !release.GitHubHost(u) {
			return u
		}
	}
	return ""
}

func SignInEnv(tool string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(tool) {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	return "BENTO_DL_" + b.String()
}

type InstallGroup struct {
	Names []string
	Env   []string
}

var NoScripts = []string{"npm_config_ignore_scripts=true"}

func InstallGroups(lock Lock, names, scripted []string) []InstallGroup {
	var signed, plain, run []InstallGroup
	var rest []string
	for _, n := range names {
		e := lock[n]
		switch {
		case e.Own != nil && e.Own.SignIn != "":
			signed = append(signed, InstallGroup{Names: []string{n}, Env: NoScripts})
		case slices.Contains(scripted, n) && FromNpm(n, e):
			run = append(run, InstallGroup{Names: []string{n}})
		default:
			rest = append(rest, n)
		}
	}
	if len(rest) > 0 {
		plain = []InstallGroup{{Names: rest, Env: NoScripts}}
	}
	return slices.Concat(signed, plain, run)
}
