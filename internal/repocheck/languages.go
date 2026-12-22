package repocheck

import (
	"encoding/json"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/caches"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

type Language struct {
	Name     string
	Files    []string
	Tools    []string
	Packages []string
	Caches   []string
	Built    []string
	Image    string
}

var Languages = []Language{
	{Name: "Go", Files: []string{"go.mod", "go.work"}, Tools: []string{"go"}, Caches: []string{"go-mod", "go-build"}},
	{Name: "TypeScript and JavaScript", Files: []string{"package.json", "package-lock.json", "yarn.lock", "pnpm-lock.yaml", "bun.lockb", "bun.lock", ".nvmrc", ".node-version"},
		Tools: []string{"node", "pnpm", "bun", "deno"}, Caches: []string{"npm", "pnpm", "yarn"}, Built: []string{"node_modules"}},
	{Name: "Python", Files: []string{"pyproject.toml", "uv.lock", "poetry.lock", "Pipfile", "Pipfile.lock", "requirements*.txt", "setup.py", "setup.cfg", ".python-version"},
		Tools: []string{"python", "uv"}, Caches: []string{"uv", "poetry", "pip"}, Built: []string{".venv"}},
	{Name: "Java", Files: []string{"pom.xml", "build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts", ".java-version", ".sdkmanrc"},
		Tools: []string{"java", "maven"}, Caches: []string{"maven", "gradle"}},
	{Name: "C#", Files: []string{"global.json", "*.csproj", "*.fsproj", "*.sln", "*.slnx", "Directory.Packages.props"}, Caches: []string{"nuget"}},
	{Name: "PHP", Files: []string{"composer.json", "composer.lock"}, Packages: []string{"php-cli", "composer"}, Caches: []string{"composer"}},
	{Name: "Swift", Files: []string{"Package.swift", ".swift-version"}, Packages: []string{"swiftlang"}, Caches: []string{"swiftpm"}},
	{Name: "C and C++", Files: []string{"CMakeLists.txt", "meson.build"}, Packages: []string{"cmake", "meson"}, Image: "gcc, g++, make"},
	{Name: "Rust", Files: []string{"Cargo.toml", "Cargo.lock"}, Tools: []string{"rust"}},
	{Name: "Ruby", Files: []string{"Gemfile", "Gemfile.lock", ".ruby-version"}, Tools: []string{"ruby"}},
}

type Need struct {
	Tool, File, Version string
}

const debianSwift = "6.0.3"

var (
	pomJava     = regexp.MustCompile(`<(maven\.compiler\.release|maven\.compiler\.source|java\.version)>\s*([0-9][0-9.]*)\s*<`)
	gradleJava  = regexp.MustCompile(`(?:JavaLanguageVersion\.of|jvmToolchain)\(\s*(\d+)\s*\)`)
	csprojNet   = regexp.MustCompile(`<TargetFrameworks?>([^<]+)<`)
	netVersion  = regexp.MustCompile(`^net(\d+\.\d+)`)
	swiftTools  = regexp.MustCompile(`^//\s*swift-tools-version:\s*([0-9][0-9.]*)`)
	firstNumber = regexp.MustCompile(`\d+(\.\d+)*`)
)

func (f *Files) readLanguages(fsys fs.FS, read func(string) ([]byte, bool)) {
	want := func(tool, version, file string) {
		if _, set := f.Versions[tool]; !set && version != "" {
			f.Versions[tool] = Wanted{Version: version, File: file}
		}
	}
	for _, l := range Languages {
		for _, pat := range l.Files {
			names, _ := fs.Glob(fsys, pat)
			for _, n := range names {
				if !slices.Contains(f.Present, n) {
					f.Present = append(f.Present, n)
				}
			}
		}
	}
	if b, ok := read("pyproject.toml"); ok {
		want("python", pythonOf(b), "pyproject.toml")
	}
	for _, name := range []string{"requirements.txt", "setup.py", "setup.cfg", "Pipfile"} {
		if _, ok := read(name); ok {
			f.Needs = append(f.Needs, Need{Tool: "python", File: name})
			break
		}
	}
	if b, ok := read("pom.xml"); ok {
		if m := pomJava.FindSubmatch(b); m != nil {
			want("java", javaLine(string(m[2])), "pom.xml")
		}
		if _, err := fs.Stat(fsys, "mvnw"); err == nil {
			f.Mvnw = true
		} else {
			f.Needs = append(f.Needs, Need{Tool: "maven", File: "pom.xml"})
		}
	}
	for _, name := range []string{"build.gradle.kts", "build.gradle"} {
		if b, ok := read(name); ok {
			if m := gradleJava.FindSubmatch(b); m != nil {
				want("java", string(m[1]), name)
			}
		}
	}
	if b, ok := read(".java-version"); ok {
		if ls := lines(b); len(ls) > 0 {
			want("java", javaLine(firstNumber.FindString(ls[0])), ".java-version")
		}
	}
	if b, ok := read(".sdkmanrc"); ok {
		for _, l := range lines(b) {
			if v, ok := strings.CutPrefix(l, "java="); ok {
				want("java", firstNumber.FindString(v), ".sdkmanrc")
			}
		}
	}
	if n, ok := f.dotnetOf(fsys, read); ok {
		f.Needs = append(f.Needs, n)
	}
	for _, name := range []string{"composer.json", "composer.lock"} {
		if _, ok := read(name); ok {
			f.Needs = append(f.Needs, Need{Tool: "php", File: name})
			break
		}
	}
	if b, ok := read("Package.swift"); ok {
		v := ""
		if ls := strings.SplitN(string(b), "\n", 2); len(ls) > 0 {
			if m := swiftTools.FindStringSubmatch(strings.TrimSpace(ls[0])); m != nil {
				v = m[1]
			}
		}
		if b, ok := read(".swift-version"); ok && v == "" {
			if ls := lines(b); len(ls) > 0 {
				v = firstNumber.FindString(ls[0])
			}
		}
		f.Needs = append(f.Needs, Need{Tool: "swift", File: "Package.swift", Version: v})
	}
	for _, b := range []struct{ file, tool string }{{"CMakeLists.txt", "cmake"}, {"meson.build", "meson"}} {
		if _, ok := read(b.file); ok {
			f.Needs = append(f.Needs, Need{Tool: b.tool, File: b.file})
		}
	}
}

func pythonOf(b []byte) string {
	var doc struct {
		Project struct {
			RequiresPython string `toml:"requires-python"`
		} `toml:"project"`
		Tool struct {
			Poetry struct {
				Dependencies map[string]any `toml:"dependencies"`
			} `toml:"poetry"`
		} `toml:"tool"`
	}
	if toml.Unmarshal(b, &doc) != nil {
		return ""
	}
	spec := doc.Project.RequiresPython
	if spec == "" {
		spec, _ = doc.Tool.Poetry.Dependencies["python"].(string)
	}
	return firstNumber.FindString(spec)
}

func javaLine(v string) string {
	if rest, ok := strings.CutPrefix(v, "1."); ok {
		return rest
	}
	return v
}

func (f *Files) dotnetOf(fsys fs.FS, read func(string) ([]byte, bool)) (Need, bool) {
	if b, ok := read("global.json"); ok {
		var doc struct {
			SDK struct {
				Version string `json:"version"`
			} `json:"sdk"`
		}
		_ = json.Unmarshal(b, &doc)
		return Need{Tool: "dotnet", File: "global.json", Version: tools.LineOf("dotnet", doc.SDK.Version)}, true
	}
	var projects []string
	for _, pat := range []string{"*.csproj", "*.fsproj", "*/*.csproj", "*/*.fsproj", "*/*/*.csproj"} {
		ms, _ := fs.Glob(fsys, pat)
		projects = append(projects, ms...)
	}
	if len(projects) == 0 {
		return Need{}, false
	}
	n := Need{Tool: "dotnet", File: projects[0]}
	for _, p := range projects {
		b, ok := read(p)
		if !ok {
			continue
		}
		for _, m := range csprojNet.FindAllSubmatch(b, -1) {
			for _, fw := range strings.Split(string(m[1]), ";") {
				if v := netVersion.FindStringSubmatch(strings.TrimSpace(fw)); v != nil && (n.Version == "" || newer(v[1], n.Version)) {
					n.Version, n.File = v[1], p
				}
			}
		}
	}
	return n, true
}

func (c *checker) needs() {
	if !c.sb.Type.Containers() || c.ownImage {
		return
	}
	for _, n := range c.f.Needs {
		id := "need:" + n.Tool
		switch n.Tool {
		case "python":
			if _, versioned := c.f.Versions["python"]; versioned || c.hasTool("python") || c.covers("python") {
				continue
			}
			c.add(id, n.File, n.File+" needs Python: the space's tools have none",
				"Add puts Python latest in the space's tools: bento installs it at the next start. bento never installs from "+n.File+".", false,
				Fix{Kind: FixAddTool, Label: "Add Python", Tool: "python", Spec: "latest"})
			c.tool("python", n.File+" needs it")
		case "maven":
			if c.hasTool("maven") {
				continue
			}
			c.add(id, n.File, "pom.xml needs Maven: the repository has no mvnw and the space has none",
				"Add puts Maven latest in the space's tools: bento installs it at the next start.", false,
				Fix{Kind: FixAddTool, Label: "Add maven", Tool: "maven", Spec: "latest"})
			c.tool("maven", "pom.xml needs it; the repository has no mvnw")
		case "dotnet":
			what := ".NET SDK"
			if n.Version != "" {
				what += " " + n.Version
			}
			c.add(id, n.File, n.File+" wants "+what+": bento's catalogue has no .NET SDK whose download it can check",
				"Add it with your own image (Use a Dockerfile…), FROM bento's.", false, Fix{Kind: FixImage, Label: "Open Image"})
		case "php":
			if c.hasPackage("php-cli") && c.hasPackage("composer") || c.hasPackage("php") && c.hasPackage("composer") {
				continue
			}
			c.add(id, n.File, n.File+" needs PHP: the space's packages have none",
				"Add puts the Debian 13 packages php-cli and composer in the space's packages"+c.checks("php-cli")+"; new agents get them.", false,
				Fix{Kind: FixAddPackage, Label: "Add php-cli and composer", Tool: "php-cli", Also: []string{"composer"}})
			c.tool("php", n.File+" needs it, with composer")
		case "swift":
			if c.hasPackage("swiftlang") {
				continue
			}
			debian := debianSwift
			if k, ok := c.f.Known["swiftlang"]; ok && k.Version != "" {
				debian = debianVersion(k.Version)
			}
			wants := "Package.swift wants Swift"
			if n.Version != "" {
				wants += " " + n.Version
			}
			if n.Version != "" && newer(n.Version, debian) && !fits("swift", n.Version, debian) {
				if !sandbox.OnThisOS(core.SandboxMac) {
					c.add(id, n.File, wants+": Debian 13 has Swift "+debian+", and bento's catalogue has no other Swift for Linux",
						"Add it with your own image (Use a Dockerfile…), FROM bento's.", false, Fix{Kind: FixImage, Label: "Open Image"})
					continue
				}
				c.add(id, n.File, wants+": Debian 13 has Swift "+debian+", and bento's catalogue has no other Swift for Linux",
					"The Mac sandbox builds it with Xcode's Swift.", false, Fix{Kind: FixUse, Label: "Use Mac Sandbox", Type: core.SandboxMac})
				continue
			}
			label := "Add Swift"
			if n.Version != "" {
				label += " " + tools.LineOf("swift", n.Version)
			}
			orMac := "; or the Mac sandbox builds it with Xcode's Swift."
			if !sandbox.OnThisOS(core.SandboxMac) {
				orMac = "; new agents get it."
			}
			c.add(id, n.File, wants+": the space's packages have none",
				"Add puts the Debian 13 package swiftlang, Swift "+debian+", in the space's packages"+c.checks("swiftlang")+orMac, false,
				Fix{Kind: FixAddPackage, Label: label, Tool: "swiftlang"})
			c.tool("swift", wants)
		case "cmake", "meson":
			if c.hasPackage(n.Tool) || c.hasTool(n.Tool) {
				continue
			}
			c.add(id, n.File, n.File+" needs "+n.Tool+": bento's image has gcc, g++ and make",
				"Add puts the Debian 13 package "+n.Tool+" in the space's packages"+c.checks(n.Tool)+"; new agents get it.", false,
				Fix{Kind: FixAddPackage, Label: "Add " + n.Tool, Tool: n.Tool})
			c.tool(n.Tool, n.File+" needs it")
		}
	}
}

func (c *checker) hasTool(name string) bool {
	_, ok := c.sb.Toolchains[name]
	return ok
}

func (c *checker) hasPackage(name string) bool { return slices.Contains(c.sb.Packages, name) }

func (c *checker) covers(tool string) bool {
	return slices.ContainsFunc(c.out, func(x Finding) bool { return x.Fix.Tool == tool || slices.Contains(x.Fix.Also, tool) })
}

func (c *checker) checks(name string) string {
	if k, ok := c.f.Known[name]; ok && len(k.Checks) > 0 {
		return " (" + strings.Join(k.Checks, ", ") + " checks it)"
	}
	return ""
}

func debianVersion(v string) string {
	if _, rest, ok := strings.Cut(v, ":"); ok {
		v = rest
	}
	v, _, _ = strings.Cut(v, "-")
	v, _, _ = strings.Cut(v, "+")
	return v
}

func (f Files) lookups() []string {
	var out []string
	for _, n := range f.Needs {
		switch n.Tool {
		case "php":
			out = append(out, "php-cli", "composer")
		case "swift":
			out = append(out, "swiftlang")
		case "cmake", "meson":
			out = append(out, n.Tool)
		}
	}
	return out
}

type Found struct {
	Language        Language
	From            []string
	Tools, Packages []string
	Mvnw            bool
	Missing         []Finding
	Caches          []core.CacheChoice
	Built           []caches.Folder
}

func LanguagesOf(f Files, sb core.Sandbox, findings []Finding) []Found {
	choices := caches.Choices(sb.Caches, f.Caches)
	var out []Found
	for _, l := range Languages {
		x := Found{Language: l, Mvnw: f.Mvnw && slices.Contains(l.Tools, "java")}
		for _, p := range f.Present {
			if slices.ContainsFunc(l.Files, func(pat string) bool { ok, _ := path.Match(pat, path.Base(p)); return ok }) {
				x.From = appendNew(x.From, p)
			}
		}
		for _, c := range f.Caches {
			if slices.Contains(l.Caches, c.Name) {
				x.From = appendNew(x.From, c.From)
			}
		}
		for _, fd := range findings {
			if fd.OK || !findingOf(l, fd) {
				continue
			}
			x.Missing = append(x.Missing, fd)
			x.From = appendNew(x.From, fd.File)
		}
		if len(x.From) == 0 {
			continue
		}
		for _, name := range l.Tools {
			if _, ok := sb.Toolchains[name]; ok {
				x.Tools = append(x.Tools, name)
			}
		}
		for _, name := range l.Packages {
			if slices.Contains(sb.Packages, name) {
				x.Packages = append(x.Packages, name)
			}
		}
		for _, c := range choices {
			if slices.Contains(l.Caches, c.Name) {
				x.Caches = append(x.Caches, c)
			}
		}
		for _, b := range f.Built {
			if slices.Contains(l.Built, path.Base(b.Path)) {
				x.Built = append(x.Built, b)
			}
		}
		out = append(out, x)
	}
	return out
}

func findingOf(l Language, fd Finding) bool {
	if fd.Fix.Tool != "" && (slices.Contains(l.Tools, fd.Fix.Tool) || slices.Contains(l.Packages, fd.Fix.Tool)) {
		return true
	}
	if strings.HasPrefix(fd.ID, "uses:") {
		return false
	}
	return slices.ContainsFunc(l.Files, func(pat string) bool { ok, _ := path.Match(pat, path.Base(fd.File)); return ok })
}

func appendNew(list []string, s string) []string {
	if s == "" || slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}

type Line struct {
	Label, Text string
	Finding     *Finding
	Change      bool
}

const (
	LineTool   = "Tool"
	LineCaches = "Caches"
	LineBuilt  = "Built in the sandbox"
)

func Lines(x Found, sb core.Sandbox, version func(name, spec string) string) []Line {
	mac := sb.Type == core.SandboxMac
	var out []Line
	var tool []string
	for _, name := range x.Tools {
		tool = append(tool, Title(name)+" "+version(name, sb.Toolchains[name]))
	}
	if !mac {
		tool = append(tool, x.Packages...)
		if x.Language.Image != "" && sb.Image.Dockerfile == "" {
			tool = append(tool, x.Language.Image+" · in bento's image")
		}
	}
	if x.Mvnw && !slices.Contains(x.Tools, "maven") {
		tool = append(tool, "mvnw in the repository")
	}
	if mac && len(x.Tools) == 0 {
		tool = append(tool, "this Mac's own, from its PATH")
	}
	label := LineTool
	if len(tool) > 0 {
		out = append(out, Line{Label: label, Text: strings.Join(tool, " · ")})
		label = ""
	}
	for i := range x.Missing {
		out = append(out, Line{Label: label, Text: x.Missing[i].Text, Finding: &x.Missing[i]})
		label = ""
	}
	var cs []string
	for _, c := range x.Caches {
		k := caches.KindOf(c)
		switch {
		case mac && len(caches.EnvOf(c, "dir")) == 0:
		case c.Off:
			cs = append(cs, k.Label+" · off")
		case mac:
			cs = append(cs, k.Label+" · this space's folder on your Mac")
		default:
			cs = append(cs, k.Label+" · "+caches.StrategyWords(c.Name, c.Strategy))
		}
	}
	if len(cs) > 0 {
		out = append(out, Line{Label: LineCaches, Text: strings.Join(cs, "; "), Change: true})
	}
	if !mac {
		var built []string
		for _, b := range x.Built {
			if slices.Contains(sb.Folders, b.Path) {
				built = append(built, b.Path+" · its own copy in the sandbox")
			} else {
				built = append(built, b.Path+" · shared with your Mac: "+b.Why)
			}
		}
		if len(built) > 0 {
			out = append(out, Line{Label: LineBuilt, Text: strings.Join(built, "; "), Change: true})
		}
	}
	return out
}

func Title(name string) string {
	if t, ok := tools.Find(name); ok {
		return t.Title
	}
	return name
}
