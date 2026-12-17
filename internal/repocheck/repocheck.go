package repocheck

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/caches"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

const maxRead = 256 << 10

type Files struct {
	Compose         string
	ComposeServices []string
	ComposePorts    []int
	Env             []EnvAddr
	Locks           []string
	Playwright      string
	Xcode           string
	GoMod           string
	Versions        map[string]Wanted
	Commands        map[string]Uses
	Taskfile        string
	Skipped         []Skip
	Known           map[string]Known
	Present         []string
	Needs           []Need
	Mvnw            bool
	Caches          []caches.Found
	Built           []caches.Folder
	hash            map[string]string
	agent           core.AgentKind
	agentTold       bool
}

type EnvAddr struct {
	File, Key string
	Host      string
	Port      int
}

func (e EnvAddr) Addr() string { return net.JoinHostPort(e.Host, strconv.Itoa(e.Port)) }

type Wanted struct{ Version, File string }

func Read(fsys fs.FS) Files {
	f := Files{Versions: map[string]Wanted{}, hash: map[string]string{}}
	read := func(name string) ([]byte, bool) {
		file, err := fsys.Open(name)
		if err != nil {
			return nil, false
		}
		defer file.Close()
		b, err := io.ReadAll(io.LimitReader(file, maxRead))
		if err != nil {
			return nil, false
		}
		sum := sha256.Sum256(b)
		f.hash[name] = hex.EncodeToString(sum[:8])
		return b, true
	}
	for _, name := range []string{"compose.yaml", "compose.yml", "docker-compose.yml", "docker-compose.yaml"} {
		if b, ok := read(name); ok {
			f.Compose = name
			f.ComposeServices, f.ComposePorts = composeOf(b)
			break
		}
	}
	for _, name := range []string{".env", ".env.local", ".env.development", ".env.test", ".env.example"} {
		if b, ok := read(name); ok {
			f.Env = append(f.Env, envAddrs(name, b)...)
		}
	}
	for _, name := range lockNames {
		if _, ok := read(name); ok {
			f.Locks = append(f.Locks, name)
		}
	}
	for _, name := range []string{"playwright.config.ts", "playwright.config.js", "playwright.config.mjs", "playwright.config.cjs"} {
		if _, ok := read(name); ok {
			f.Playwright = name
			break
		}
	}
	if b, ok := read("package.json"); ok && f.Playwright == "" && usesPlaywright(b) {
		f.Playwright = "package.json"
	}
	if entries, err := fs.ReadDir(fsys, "."); err == nil {
		for _, e := range entries {
			if ext := path.Ext(e.Name()); e.IsDir() && (ext == ".xcodeproj" || ext == ".xcworkspace") {
				f.Xcode = e.Name()
				f.hash[e.Name()] = e.Name()
				break
			}
		}
	}
	if b, ok := read("go.mod"); ok {
		f.GoMod = goModVersion(b)
	}
	if b, ok := read(".tool-versions"); ok {
		for _, line := range lines(b) {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				f.Versions[toolName(fields[0])] = Wanted{Version: fields[1], File: ".tool-versions"}
			}
		}
	}
	for _, v := range []struct{ file, tool string }{{".nvmrc", "node"}, {".node-version", "node"}, {".python-version", "python"}, {".ruby-version", "ruby"}} {
		if b, ok := read(v.file); ok {
			if _, set := f.Versions[v.tool]; !set {
				if ls := lines(b); len(ls) > 0 {
					f.Versions[v.tool] = Wanted{Version: strings.TrimPrefix(strings.Fields(ls[0])[0], "v"), File: v.file}
				}
			}
		}
	}
	f.readLanguages(fsys, read)
	return f
}

var lockNames = []string{"package-lock.json", "yarn.lock", "pnpm-lock.yaml", "bun.lockb", "bun.lock", "Gemfile.lock", "Cargo.lock", "poetry.lock", "uv.lock", "Pipfile.lock", "composer.lock", "mix.lock"}

func lockTool(name string) (tool, title string) {
	switch name {
	case "package-lock.json", "yarn.lock":
		return "node", "Node"
	case "pnpm-lock.yaml":
		return "pnpm", "pnpm"
	case "bun.lockb", "bun.lock":
		return "bun", "Bun"
	case "Gemfile.lock":
		return "ruby", "Ruby"
	case "Cargo.lock":
		return "rust", "Rust"
	case "poetry.lock", "Pipfile.lock":
		return "python", "Python"
	case "uv.lock":
		return "uv", "uv"
	case "mix.lock":
		return "", "Elixir (mix)"
	}
	return "", name
}

func lines(b []byte) []string {
	var out []string
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

func composeOf(b []byte) (services []string, ports []int) {
	var inServices bool
	var name, img string
	flush := func() {
		if name == "" {
			return
		}
		if img != "" {
			services = append(services, img)
		} else {
			services = append(services, name)
		}
		name, img = "", ""
	}
	for _, raw := range strings.Split(string(b), "\n") {
		line := strings.TrimRight(raw, " \r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		switch {
		case indent == 0:
			flush()
			inServices = trimmed == "services:"
		case !inServices:
		case indent == 2 && strings.HasSuffix(trimmed, ":"):
			flush()
			name = strings.TrimSuffix(trimmed, ":")
		case strings.HasPrefix(trimmed, "image:"):
			img = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "image:")), `"'`)
		case strings.HasPrefix(trimmed, "ports:") && strings.Contains(trimmed, "["):
			list := strings.TrimSpace(strings.TrimPrefix(trimmed, "ports:"))
			for _, item := range strings.Split(strings.Trim(list, "[]"), ",") {
				if p, ok := publishedPort(strings.Trim(strings.TrimSpace(item), `"'`)); ok && !slices.Contains(ports, p) {
					ports = append(ports, p)
				}
			}
		case strings.HasPrefix(trimmed, "- "):
			if p, ok := publishedPort(strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")), `"'`)); ok && !slices.Contains(ports, p) {
				ports = append(ports, p)
			}
		}
	}
	flush()
	sort.Ints(ports)
	return services, ports
}

func publishedPort(s string) (int, bool) {
	parts := strings.Split(s, ":")
	if len(parts) < 2 {
		return 0, false
	}
	p, err := strconv.Atoi(strings.Split(parts[len(parts)-2], "-")[0])
	return p, err == nil && p > 0 && p < 65536
}

var defaultPorts = map[string]int{"postgres": 5432, "postgresql": 5432, "mysql": 3306, "redis": 6379, "rediss": 6379, "mongodb": 27017, "amqp": 5672, "http": 80, "https": 443, "nats": 4222}

var hostPort = regexp.MustCompile(`^([A-Za-z0-9.\-]+|\[[0-9a-fA-F:]+\]):(\d{1,5})(/.*)?$`)

func envAddrs(file string, b []byte) []EnvAddr {
	var out []EnvAddr
	for _, line := range lines(b) {
		line = strings.TrimPrefix(line, "export ")
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key, val = strings.TrimSpace(key), strings.Trim(strings.TrimSpace(val), `"'`)
		host, port := "", 0
		if u, err := url.Parse(val); err == nil && u.Scheme != "" && u.Host != "" {
			host = u.Hostname()
			if p, err := strconv.Atoi(u.Port()); err == nil {
				port = p
			} else {
				port = defaultPorts[u.Scheme]
			}
		} else if m := hostPort.FindStringSubmatch(val); m != nil {
			host = strings.Trim(m[1], "[]")
			port, _ = strconv.Atoi(m[2])
		}
		if port > 0 && localHost(host) {
			out = append(out, EnvAddr{File: file, Key: key, Host: host, Port: port})
		}
	}
	return out
}

func localHost(h string) bool {
	switch strings.ToLower(h) {
	case "localhost", "127.0.0.1", "0.0.0.0", "::1", "host.docker.internal":
		return true
	}
	return false
}

func usesPlaywright(b []byte) bool {
	var pkg struct {
		Deps    map[string]string `json:"dependencies"`
		DevDeps map[string]string `json:"devDependencies"`
	}
	if json.Unmarshal(b, &pkg) != nil {
		return false
	}
	for _, m := range []map[string]string{pkg.Deps, pkg.DevDeps} {
		if _, ok := m["@playwright/test"]; ok {
			return true
		}
		if _, ok := m["playwright"]; ok {
			return true
		}
	}
	return false
}

func goModVersion(b []byte) string {
	var want, tool string
	for _, line := range lines(b) {
		f := strings.Fields(line)
		switch {
		case len(f) == 2 && f[0] == "go":
			want = f[1]
		case len(f) == 2 && f[0] == "toolchain":
			tool = strings.TrimPrefix(f[1], "go")
		}
	}
	if tool != "" && newer(tool, want) {
		return tool
	}
	return want
}

func toolName(s string) string {
	switch s {
	case "nodejs":
		return "node"
	case "golang":
		return "go"
	}
	return s
}

func toolTitle(s string) string {
	switch s {
	case "node":
		return "Node"
	case "go":
		return "Go"
	case "python":
		return "Python"
	case "ruby":
		return "Ruby"
	case "java":
		return "Java"
	case "rust":
		return "Rust"
	}
	return s
}

func newer(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(pa), len(pb)) {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func fits(tool, want, spec string) bool {
	if spec == "latest" || spec == "lts" {
		return true
	}
	w, h := strings.Split(want, "."), strings.Split(spec, ".")
	for i := 0; i < lineParts(tool) && i < len(w) && i < len(h); i++ {
		if w[i] != h[i] {
			return false
		}
	}
	return true
}

func lineParts(tool string) int {
	if tool == "node" || tool == "java" {
		return 1
	}
	return 2
}

func lineOf(tool, version string) string {
	parts := strings.Split(version, ".")
	if n := lineParts(tool); len(parts) > n {
		parts = parts[:n]
	}
	return strings.Join(parts, ".")
}

type FixKind int

const (
	FixNone FixKind = iota
	FixAllowPorts
	FixHostNetwork
	FixSudo
	FixWebKit
	FixUse
	FixImage
	FixAddTool
	FixFreeze
	FixAddPackage
	FixOwnTool
)

type Fix struct {
	Kind       FixKind
	Label      string
	Ports      []int
	Type       core.SandboxType
	Tool, Spec string
	Also       []string
	Backend    string
	Why        string
}

func (fx Fix) Apply(sb core.Sandbox) core.Sandbox {
	switch fx.Kind {
	case FixAllowPorts:
		for _, p := range fx.Ports {
			if sb.Type.Containers() {
				addr := "host.docker.internal:" + strconv.Itoa(p)
				if !slices.ContainsFunc(sb.Except, func(e core.NetException) bool { return e.Address == addr }) {
					sb.Except = append(slices.Clone(sb.Except), core.NetException{Address: addr})
				}
				continue
			}
			if !slices.ContainsFunc(sb.Ports, func(x core.SandboxPort) bool { return x.Port == p }) {
				sb.Ports = append(slices.Clone(sb.Ports), core.SandboxPort{Port: p})
			}
		}
	case FixHostNetwork:
		sb.Network = core.NetHost
	case FixSudo:
		sb.AllowSudo = true
	case FixWebKit:
		if !slices.Contains(sb.Extras, core.ExtraWebKit) {
			sb.Extras = append(slices.Clone(sb.Extras), core.ExtraWebKit)
		}
	case FixUse:
		sb, _ = sandbox.SwitchPreset(sb, fx.Type)
	case FixAddTool:
		next := maps.Clone(sb.Toolchains)
		if next == nil {
			next = map[string]string{}
		}
		next[fx.Tool] = fx.Spec
		sb.Toolchains = next
	case FixAddPackage:
		for _, name := range append([]string{fx.Tool}, fx.Also...) {
			if !slices.Contains(sb.Packages, name) {
				sb.Packages = append(slices.Clone(sb.Packages), name)
			}
		}
	}
	return sb
}

type Finding struct {
	ID                             string
	File                           string
	Text                           string
	Help                           string
	OK                             bool
	Fix                            Fix
	Hash                           string
	Tool, Says, Full, WhyNot, Also string
	Weak                           bool
}

func (f Finding) Key() string { return f.ID + "@" + f.Hash }

func Quiet(fs []Finding, dismissed []string) []Finding {
	var out []Finding
	for _, f := range fs {
		if !slices.Contains(dismissed, f.Key()) {
			out = append(out, f)
		}
	}
	return out
}

func Check(f Files, sb core.Sandbox) []Finding {
	if !sb.On() {
		return nil
	}
	c := checker{f: f, sb: sb, name: sandbox.PresetOf(sb.Type).Name(), ownImage: sb.Image.Dockerfile != ""}
	c.compose()
	c.env()
	c.locks()
	c.playwright()
	c.xcode()
	c.goMod()
	c.versions()
	c.needs()
	c.uses()
	return c.out
}

type checker struct {
	f        Files
	sb       core.Sandbox
	name     string
	ownImage bool
	out      []Finding
}

func (c *checker) add(id, file, text, help string, ok bool, fix Fix) {
	c.out = append(c.out, Finding{ID: id, File: file, Text: text, Help: help, OK: ok, Fix: fix, Hash: c.f.hash[file]})
}

func (c *checker) tool(tool, says string) {
	x := &c.out[len(c.out)-1]
	x.Tool, x.Says = tool, says
}

func (c *checker) macPortsBlocked() bool {
	switch c.sb.Network {
	case core.NetNoLocal, core.NetListed:
		return true
	}
	return false
}

func (c *checker) letThrough(port int) bool {
	if c.sb.Type.Containers() {
		return slices.ContainsFunc(c.sb.Except, func(e core.NetException) bool {
			h, p, err := net.SplitHostPort(e.Address)
			return err == nil && localHost(h) && p == strconv.Itoa(port)
		})
	}
	return slices.ContainsFunc(c.sb.Ports, func(p core.SandboxPort) bool { return p.Port == port })
}

func allowFix(ports []int) Fix {
	var a []string
	for _, p := range ports {
		a = append(a, strconv.Itoa(p))
	}
	label := "Allow Port " + a[0]
	if len(a) > 1 {
		label = "Allow Ports " + strings.Join(a, ", ")
	}
	return Fix{Kind: FixAllowPorts, Label: label, Ports: ports}
}

func (c *checker) compose() {
	if c.f.Compose == "" {
		return
	}
	what := strings.Join(c.f.ComposeServices, ", ")
	if what == "" {
		what = c.f.Compose
	}
	why := "bento's image has no docker command"
	help := "Run it on your Mac and let agents reach its ports, or use your own image with Docker in it."
	switch {
	case c.sb.Type == core.SandboxMac:
		why = "Docker can't run inside the Mac sandbox"
		help = "Run it on your Mac; agents reach its ports as your network lets them."
	case c.ownImage && (c.sb.Type == core.SandboxVM || c.sb.Docker == core.DockerSocket):
		where := "the Private VM has its own Docker"
		if c.sb.Type == core.SandboxDocker {
			where = "your Docker's socket is in"
		}
		c.add("compose", c.f.Compose, what+": "+where+"; your image needs the docker command", "", true, Fix{})
		return
	}
	fix := c.composePorts()
	text := what + ": agents can't run docker compose here: " + why
	if fix.Kind == FixAllowPorts {
		text = what + ": compose runs on your Mac (" + why + "), where agents can't reach its " + portsWords(fix.Ports)
	}
	c.add("compose", c.f.Compose, text, help, false, fix)
}

func portsWords(ports []int) string {
	var a []string
	for _, p := range ports {
		a = append(a, strconv.Itoa(p))
	}
	if len(a) == 1 {
		return "port " + a[0]
	}
	return "ports " + strings.Join(a, ", ")
}

func (c *checker) composePorts() Fix {
	var blocked []int
	for _, p := range c.f.ComposePorts {
		if c.macPortsBlocked() && !c.letThrough(p) {
			blocked = append(blocked, p)
		}
	}
	if len(blocked) == 0 {
		if c.sb.Type.Containers() {
			return Fix{Kind: FixImage, Label: "Open Image"}
		}
		return Fix{}
	}
	return allowFix(blocked)
}

func (c *checker) env() {
	seen := map[string]bool{}
	for _, e := range c.f.Env {
		id := "env:" + e.Addr()
		if seen[id] {
			continue
		}
		seen[id] = true
		lead := e.Key + " → " + e.Addr()
		inside := "host.docker.internal:" + strconv.Itoa(e.Port)
		switch {
		case c.sb.Type == core.SandboxMac && c.sb.Network == core.NetListed && !c.letThrough(e.Port):
			c.add(id, e.File, lead+": blocked: the Mac sandbox lets through only the ports you list",
				"Allow lets agents reach port "+strconv.Itoa(e.Port)+" on your Mac, nothing else there.", false, allowFix([]int{e.Port}))
		case !c.sb.Type.Containers() || c.sb.Network == core.NetHost:
		case c.macPortsBlocked() && c.letThrough(e.Port):
			c.add(id, e.File, lead+": let through; agents reach it as "+inside, "", true, Fix{})
		case c.macPortsBlocked():
			c.add(id, e.File, lead+": blocked in "+c.name+", and localhost there is the container",
				"Allow lets agents reach port "+strconv.Itoa(e.Port)+" on your Mac, as "+inside+", nothing else there.", false, allowFix([]int{e.Port}))
		default:
			c.add(id, e.File, lead+": in "+c.name+", localhost is the container; your Mac's port is "+inside,
				"On the Host network, localhost is your Mac's; or point "+e.Key+" at "+inside+".", false, Fix{Kind: FixHostNetwork, Label: "Use Host Network"})
		}
	}
}

func (c *checker) locks() {
	if !c.sb.Type.Containers() || c.ownImage {
		return
	}
	for _, l := range c.f.Locks {
		if l == "composer.lock" {
			continue
		}
		tool, title := lockTool(l)
		if tool == "" {
			c.add("lock:"+l, l, title+" isn't in bento's catalogue",
				"Add it with your own image (Use a Dockerfile…), FROM bento's.", false, Fix{Kind: FixImage, Label: "Open Image"})
			continue
		}
		if _, ok := c.sb.Toolchains[tool]; ok {
			continue
		}
		spec := "latest"
		if t, ok := tools.Find(tool); ok && t.LTS != tools.NoLTS {
			spec = "lts"
		}
		c.add("lock:"+l, l, l+" needs "+title+": the space's tools have none",
			"Add puts "+title+" "+spec+" in the space's tools: bento installs it at the next start.", false, Fix{Kind: FixAddTool, Label: "Add " + title, Tool: tool, Spec: spec})
		c.tool(tool, l+" needs it")
	}
}

func (c *checker) playwright() {
	if c.f.Playwright == "" {
		return
	}
	switch {
	case c.sb.Type == core.SandboxMac:
		if !slices.Contains(c.sb.Extras, core.ExtraWebKit) {
			c.add("playwright", c.f.Playwright, "Playwright: Chromium won't start inside the Mac sandbox; WebKit needs its extra",
				"Allow WebKit lets its pages load outside the network setting.", false, Fix{Kind: FixWebKit, Label: "Allow WebKit"})
		}
	case c.ownImage:
	case c.sb.Type == core.SandboxVM || c.sb.AllowSudo:
		c.add("playwright", c.f.Playwright, "Playwright: agents install its browsers with sudo (npx playwright install --with-deps)", "", true, Fix{})
	default:
		c.add("playwright", c.f.Playwright, "Playwright: its browsers aren't in bento's image, and installing them needs sudo",
			"Allow Sudo lets agents be root inside the container, never on your Mac.", false, Fix{Kind: FixSudo, Label: "Allow Sudo"})
	}
}

func (c *checker) xcode() {
	if c.f.Xcode == "" || !c.sb.Type.Containers() {
		return
	}
	if !sandbox.OnThisOS(core.SandboxMac) {
		c.add("xcode", c.f.Xcode, c.f.Xcode+": macOS and iOS builds need macOS; "+c.name+" is Linux",
			"Nothing on Linux builds them: agents can still read and edit the code.", false, Fix{Kind: FixNone})
		return
	}
	c.add("xcode", c.f.Xcode, c.f.Xcode+": macOS and iOS builds need macOS; "+c.name+" is Linux",
		"The Mac sandbox builds them with your Xcode.", false, Fix{Kind: FixUse, Label: "Use Mac Sandbox", Type: core.SandboxMac})
}

func (c *checker) goMod() {
	if c.f.GoMod == "" {
		return
	}
	spec, has := c.sb.Toolchains["go"]
	if !has && (!c.sb.Type.Containers() || c.ownImage) {
		return
	}
	want := lineOf("go", c.f.GoMod)
	switch {
	case !has:
		c.add("go.mod", "go.mod", "go.mod wants Go "+c.f.GoMod+": the space's tools have none",
			"Add puts Go "+want+" in the space's tools: bento installs it at the next start. bento never installs from go.mod.", false, Fix{Kind: FixAddTool, Label: "Add Go " + want, Tool: "go", Spec: want})
		c.tool("go", "go.mod wants Go "+want)
	case spec != "latest" && spec != "lts" && newer(c.f.GoMod, spec) && !fits("go", c.f.GoMod, spec):
		c.add("go.mod", "go.mod", "go.mod wants Go "+c.f.GoMod+": the space's tools have Go "+spec,
			"go fetches the newer toolchain itself when the network lets it; or the space's tools take Go "+want+".", false, Fix{Kind: FixAddTool, Label: "Use Go " + want, Tool: "go", Spec: want})
		c.tool("go", "go.mod wants Go "+c.f.GoMod+"; the space's tools have Go "+spec)
	default:
		c.add("go.mod", "go.mod", fmt.Sprintf("go %s: Go %s from the space's tools builds it", c.f.GoMod, spec), "", true, Fix{})
		c.tool("go", "go.mod wants Go "+c.f.GoMod+"; the space's Go "+spec+" builds it")
	}
}

func (c *checker) versions() {
	if !c.sb.Type.Containers() || c.ownImage {
		return
	}
	names := make([]string, 0, len(c.f.Versions))
	for k := range c.f.Versions {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, tool := range names {
		w := c.f.Versions[tool]
		if tool == "go" {
			continue
		}
		t, known := tools.Find(tool)
		if k, ok := c.f.Known[tool]; !known && ok && k.Source != FromPicks {
			if !c.has(k) {
				c.suggest(Finding{ID: "tool:" + tool, File: w.File, Hash: c.f.hash[w.File], Text: w.File + " wants " + tool + " " + w.Version,
					Tool: toolLabel(tool, k.Name), Says: w.File + " wants " + tool + " " + w.Version, Also: c.dockerWords(tool, k.Name)}, tool, k, w.Version)
			}
			continue
		}
		if !known {
			c.add("tool:"+tool, w.File, w.File+" wants "+toolTitle(tool)+" "+w.Version+": it isn't in bento's catalogue",
				"Add it with your own image (Use a Dockerfile…), FROM bento's.", false, Fix{Kind: FixImage, Label: "Open Image"})
			continue
		}
		want := lineOf(tool, w.Version)
		spec, has := c.sb.Toolchains[tool]
		switch {
		case !has:
			c.add("tool:"+tool, w.File, w.File+" wants "+t.Title+" "+w.Version+": the space's tools have none",
				"Add puts "+t.Title+" "+want+" in the space's tools: bento never installs from "+w.File+".", false, Fix{Kind: FixAddTool, Label: "Add " + t.Title + " " + want, Tool: tool, Spec: want})
			c.tool(tool, w.File+" wants "+t.Title+" "+w.Version)
		case !fits(tool, w.Version, spec):
			c.add("tool:"+tool, w.File, w.File+" wants "+t.Title+" "+w.Version+": the space's tools have "+t.Title+" "+spec,
				"", false, Fix{Kind: FixAddTool, Label: "Use " + t.Title + " " + want, Tool: tool, Spec: want})
			c.tool(tool, w.File+" wants "+t.Title+" "+w.Version+"; the space's tools have "+t.Title+" "+spec)
		}
	}
}
