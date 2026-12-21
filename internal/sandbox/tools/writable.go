package tools

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var shortName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

var versionText = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+~-]*$`)

var aquaPackage = regexp.MustCompile(`^aqua:[A-Za-z0-9][A-Za-z0-9._-]*(/[A-Za-z0-9][A-Za-z0-9._-]*)+$`)

var reservedNames = []string{
	"claude", "codex", "opencode", "bento", "bento-agent", "mise",
	"sh", "bash", "zsh", "env", "sudo",
	"git", "ssh", "curl", "pbcopy", "pbpaste", "xdg-open",
}

var agentPackages = map[string]string{"@openai/codex": "codex", "opencode-ai": "opencode"}

var pathDirs = []string{"/bin", "/sbin", "/usr/bin", "/usr/sbin", "/usr/local/bin", "/usr/local/sbin"}

func reserved(name string) bool {
	return slices.Contains(reservedNames, strings.TrimRight(strings.ToLower(name), ". "))
}

func ReservedName(name string) string {
	if !reserved(name) {
		return ""
	}
	return fmt.Sprintf("%q is a program Bento or the agents run: a space's tool never takes its name", name)
}

func reservedOnPath(name string, e Entry, pick bool) string {
	refuse := func(what, n string) string {
		return fmt.Sprintf("%s %q is a program Bento or the agents run: a space's tool never puts one by that name on PATH", what, n)
	}
	if !pick && reserved(name) {
		return ReservedName(name)
	}
	if FromNpm(name, e) {
		pkg := NpmPackage(name, e)
		last := pkg[strings.LastIndex(pkg, "/")+1:]
		if _, agent := agentPackages[pkg]; !agent && reserved(last) {
			return refuse("its package", pkg)
		}
	}
	if e.Own != nil {
		if reserved(e.Own.Bin) {
			return refuse("its command", e.Own.Bin)
		}
		if at := strings.TrimRight(e.Own.AlsoAt, "/"); at != "" {
			if reserved(at[strings.LastIndex(at, "/")+1:]) {
				return refuse("its also-at", e.Own.AlsoAt)
			}
			if slices.Contains(pathDirs, at) {
				return fmt.Sprintf("its also-at %q is a folder of PATH: name the path of the link itself, like %s/%s", e.Own.AlsoAt, at, name)
			}
		}
	}
	return ""
}

func Unwritable(name string, e Entry) string {
	if at := EntryTemplated(name, e); at != "" {
		return at + " has {{, {% or {#, which mise would run as a template"
	}
	_, pick := Find(name)
	if why := reservedOnPath(name, e, pick); why != "" {
		return why
	}
	switch {
	case e.Own != nil, pick:
		if !shortName.MatchString(name) {
			return fmt.Sprintf("%q isn't a tool's name: letters, digits and . _ -", name)
		}
	case IsNpm(name), IsGo(name):
	default:
		if !shortName.MatchString(name) {
			return fmt.Sprintf("%q isn't a tool's name: a short name of mise's registry, npm:package or go:module/path", name)
		}
	}
	for p := range e.Files {
		if !slices.Contains(Platforms, p) {
			return fmt.Sprintf("files has %q, which isn't a platform: %s", string(p), platformList())
		}
	}
	if e.Version != "" && !versionText.MatchString(e.Version) {
		return fmt.Sprintf("version %q has more than letters, digits and . _ + ~ -", e.Version)
	}
	if e.Graph != nil {
		if !FromNpm(name, e) {
			return "dependency graph is an npm tool's, and this isn't one"
		}
		if err := CheckGraph(e.Graph); err != nil {
			return "dependency graph: " + err.Error()
		}
	}
	if !backendOK(name, e, pick) {
		if pick {
			return fmt.Sprintf("backend %q isn't %s's (%s): it would install another program under its name", e.Backend, name, PickBackend(name))
		}
		return fmt.Sprintf("backend %q isn't one bento installs from (aqua:owner/repo, npm:package, http:name): mise would install it with another program, which runs the package's own code", e.Backend)
	}
	return ""
}

var pickBackends = map[string]string{
	"uv":        "aqua:astral-sh/uv",
	"pnpm":      "aqua:pnpm/pnpm",
	"maven":     "aqua:apache/maven",
	"terraform": "aqua:hashicorp/terraform",
	"kubectl":   "aqua:kubernetes/kubernetes/kubectl",
	"helm":      "aqua:helm/helm",
}

func PickBackend(name string) string {
	if b, ok := pickBackends[name]; ok {
		return b
	}
	return "core:" + name
}

func backendOK(name string, e Entry, pick bool) bool {
	b := e.Backend
	switch {
	case b == "":
		return true
	case e.Own != nil:
		return true
	case pick:
		return b == PickBackend(name)
	case IsGo(name):
		return b == name
	case aquaPackage.MatchString(b), IsNpm(b):
		return true
	case strings.HasPrefix(b, "http:"):
		return shortName.MatchString(strings.TrimPrefix(b, "http:"))
	}
	return false
}

func platformList() string {
	ps := make([]string, len(Platforms))
	for i, p := range Platforms {
		ps[i] = string(p)
	}
	return strings.Join(ps, ", ")
}

func CheckWritable(lock Lock, names []string) error {
	for _, n := range names {
		e, ok := lock[n]
		if !ok {
			continue
		}
		if why := Unwritable(n, e); why != "" {
			return fmt.Errorf("%s's %s: bento doesn't install it", n, why)
		}
		if FromNpm(n, e) && e.Graph == nil {
			return fmt.Errorf("%s has no dependency graph: bento doesn't install it", n)
		}
	}
	return nil
}

func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		i += n
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\r':
			b.WriteString(`\r`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func tomlKey(k string) string {
	if k != "" && strings.IndexFunc(k, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_')
	}) < 0 {
		return k
	}
	return tomlString(k)
}
