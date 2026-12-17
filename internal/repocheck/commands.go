package repocheck

import (
	"bufio"
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

type Repo struct {
	Tracked    []string
	Marked     map[string]string
	Look       Lookup
	Dockerfile string
}

var commandOf = map[string]string{
	"npm": "node", "npx": "node", "corepack": "node", "python3": "python", "pip": "python", "pip3": "python",
	"cargo": "rust", "rustc": "rust", "rustup": "rust", "gofmt": "go", "javac": "java", "bunx": "bun",
	"uvx": "uv", "mvn": "maven",
}

type KnownSource int

const (
	FromPicks KnownSource = iota
	FromRegistry
	FromDebian
)

func (s KnownSource) Title() string {
	switch s {
	case FromPicks:
		return "bento's picks"
	case FromRegistry:
		return "mise's registry"
	}
	return "Debian 13 packages"
}

type Known struct {
	Name    string
	Source  KnownSource
	Backend string
	Checks  []string
	Greyed  string
	Trap    string
	Version string
	NoProof bool
}

type Lookup func(command string) (Known, bool)

func picksOnly(name string) (Known, bool) {
	t, ok := tools.Find(name)
	if !ok {
		return Known{}, false
	}
	checks := t.Checked
	if checks == "" {
		checks = "the checksum in bento's lock"
	}
	return Known{Name: t.Name, Source: FromPicks, Checks: []string{checks}}, true
}

type Uses struct {
	Count int
	Files []FileUses
}

type FileUses struct {
	File  string
	Count int
}

type Skip struct {
	Folder string
	Count  int
	What   string
}

func (s Skip) Words() string {
	if strings.HasPrefix(s.What, "linguist-") {
		return "skipped " + s.Folder + ": " + strings.TrimPrefix(s.What, "linguist-")
	}
	return "skipped " + s.Folder + ": " + strconv.Itoa(s.Count) + " " + s.What
}

const repeatAt = 20

var manifests = []string{"go.mod", "package.json", "Taskfile.yml", "Makefile", "Cargo.toml", "pyproject.toml", "composer.json", "Gemfile"}

func ReadRepo(fsys fs.FS, r Repo) Files {
	f := Read(fsys)
	if b, ok := readFile(fsys, "mise.toml", f.hash); ok {
		f.miseTools(b)
	} else if b, ok := readFile(fsys, ".mise.toml", f.hash); ok {
		f.miseTools(b)
	}
	look := r.Look
	if look == nil {
		look = picksOnly
	}
	if r.Tracked != nil {
		f.Commands = map[string]Uses{}
		skipped, skip := collections(r.Tracked)
		f.Skipped = skipped
		for _, p := range slices.Sorted(maps.Keys(r.Marked)) {
			if slices.Contains(r.Tracked, p) {
				f.Skipped = append(f.Skipped, Skip{Folder: p, Count: 1, What: r.Marked[p]})
			}
		}
		counts := map[string]map[string]int{}
		for _, p := range Candidates(r.Tracked) {
			if skip(p) || r.Marked[p] != "" {
				continue
			}
			b, ok := readFile(fsys, p, f.hash)
			if !ok {
				continue
			}
			if isTaskfile(p) && (f.Taskfile == "" || len(p) < len(f.Taskfile)) {
				f.Taskfile = p
			}
			for _, name := range commandsOf(p, b) {
				if counts[name] == nil {
					counts[name] = map[string]int{}
				}
				counts[name][p]++
			}
		}
		if r.Dockerfile != "" && !skip(r.Dockerfile) {
			if b, ok := readFile(fsys, r.Dockerfile, f.hash); ok {
				for _, name := range dockerfileCommands(b) {
					if counts[name] == nil {
						counts[name] = map[string]int{}
					}
					counts[name][r.Dockerfile]++
				}
			}
		}
		for cmd, tool := range commandOf {
			if byFile, ok := counts[cmd]; ok {
				if counts[tool] == nil {
					counts[tool] = map[string]int{}
				}
				for file, n := range byFile {
					counts[tool][file] += n
				}
				delete(counts, cmd)
			}
		}
		floor := image.Commands()
		for name, byFile := range counts {
			if floor[name] || notTools[name] {
				continue
			}
			u := Uses{}
			for file, n := range byFile {
				u.Count += n
				u.Files = append(u.Files, FileUses{File: file, Count: n})
			}
			slices.SortFunc(u.Files, func(a, b FileUses) int {
				return cmp.Or(b.Count-a.Count, strings.Compare(a.File, b.File))
			})
			f.Commands[name] = u
			f.hash["uses:"+name] = f.usesHash(name, u)
		}
		if f.Taskfile != "" {
			f.hash["uses:task"] = f.usesHash("task", f.Commands["task"])
		}
	}
	f.Known = map[string]Known{}
	names := slices.Collect(maps.Keys(f.Commands))
	names = append(names, slices.Collect(maps.Keys(f.Versions))...)
	if f.Taskfile != "" {
		names = append(names, "task")
	}
	names = append(names, f.lookups()...)
	for _, n := range names {
		if k, ok := look(n); ok {
			f.Known[n] = k
		}
	}
	return f
}

func (f Files) usesHash(name string, u Uses) string {
	var parts []string
	for _, x := range u.Files {
		parts = append(parts, x.File+"="+f.hash[x.File])
	}
	if name == "task" && f.Taskfile != "" {
		parts = append(parts, f.Taskfile+"="+f.hash[f.Taskfile])
	}
	slices.Sort(parts)
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:8])
}

func readFile(fsys fs.FS, name string, hash map[string]string) ([]byte, bool) {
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
	hash[name] = hex.EncodeToString(sum[:8])
	return b, true
}

var notTools = map[string]bool{"bento": true, "bento-agent": true}

func Candidates(tracked []string) []string {
	var out []string
	for _, p := range tracked {
		if kindOf(p) != notRead {
			out = append(out, p)
		}
	}
	return out
}

type fileKind int

const (
	notRead fileKind = iota
	taskfile
	makefile
	script
	markdown
)

func isTaskfile(p string) bool {
	switch strings.ToLower(path.Base(p)) {
	case "taskfile.yml", "taskfile.yaml", "taskfile.dist.yml", "taskfile.dist.yaml":
		return true
	}
	return false
}

func kindOf(p string) fileKind {
	base := path.Base(p)
	switch {
	case isTaskfile(p):
		return taskfile
	case base == "Makefile" || base == "makefile" || base == "GNUmakefile" || strings.HasSuffix(base, ".mk"):
		return makefile
	case strings.HasSuffix(base, ".sh") || strings.HasSuffix(base, ".bash"):
		return script
	case base == "CLAUDE.md" || base == "AGENTS.md":
		return markdown
	case strings.HasSuffix(base, ".md") && (strings.HasPrefix(p, ".claude/skills/") || strings.Contains(p, "/.claude/skills/")):
		return markdown
	}
	return notRead
}

func collections(tracked []string) ([]Skip, func(string) bool) {
	type found struct {
		n    int
		what string
	}
	chosen := map[string]found{}
	for _, m := range manifests {
		n := map[string]int{}
		for _, p := range tracked {
			if path.Base(p) != m {
				continue
			}
			for dir := path.Dir(p); dir != "." && dir != "/"; dir = path.Dir(dir) {
				n[dir]++
			}
		}
		for dir, count := range n {
			if count < repeatAt {
				continue
			}
			fans := true
			for sub, c := range n {
				if path.Dir(sub) == dir && 2*c >= count {
					fans = false
					break
				}
			}
			if fans && count > chosen[dir].n {
				chosen[dir] = found{n: count, what: m}
			}
		}
	}
	var dirs []string
	for dir := range chosen {
		outer := true
		for other := range chosen {
			if other != dir && strings.HasPrefix(dir, other+"/") {
				outer = false
			}
		}
		if outer {
			dirs = append(dirs, dir)
		}
	}
	slices.Sort(dirs)
	var out []Skip
	for _, d := range dirs {
		out = append(out, Skip{Folder: d, Count: chosen[d].n, What: chosen[d].what})
	}
	return out, func(p string) bool {
		return slices.ContainsFunc(dirs, func(d string) bool { return strings.HasPrefix(p, d+"/") })
	}
}

func commandsOf(p string, b []byte) []string {
	switch kindOf(p) {
	case taskfile:
		return taskfileCommands(b)
	case makefile:
		return makefileCommands(b)
	case script:
		return scriptCommands(b)
	case markdown:
		return markdownCommands(b)
	}
	return nil
}

func splitLines(b []byte) []string {
	var out []string
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 64<<10), maxRead)
	for sc.Scan() {
		out = append(out, strings.TrimRight(sc.Text(), "\r"))
	}
	return out
}

func indentOf(line string) int { return len(line) - len(strings.TrimLeft(line, " \t")) }

func taskfileCommands(b []byte) []string {
	var out []string
	lines := splitLines(b)
	cmdsAt := -1
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		ind := indentOf(line)
		if cmdsAt >= 0 && ind <= cmdsAt {
			cmdsAt = -1
		}
		if trimmed == "cmds:" {
			cmdsAt = ind
			continue
		}
		value, isCmd := "", false
		switch {
		case cmdsAt >= 0 && strings.HasPrefix(trimmed, "- "):
			item := strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
			if k, v, ok := yamlKey(item); ok {
				if k != "cmd" && k != "defer" {
					continue
				}
				value = v
			} else {
				value = item
			}
			isCmd = true
		case strings.HasPrefix(trimmed, "cmd:"):
			value, isCmd = strings.TrimSpace(strings.TrimPrefix(trimmed, "cmd:")), true
		}
		if !isCmd {
			continue
		}
		if blockScalar(value) {
			for i+1 < len(lines) && (strings.TrimSpace(lines[i+1]) == "" || indentOf(lines[i+1]) > ind) {
				i++
				out = append(out, lineCommands(lines[i])...)
			}
			continue
		}
		out = append(out, lineCommands(unquote(value))...)
	}
	return out
}

func yamlKey(s string) (key, value string, ok bool) {
	k, v, ok := strings.Cut(s, ":")
	if !ok || k == "" || strings.ContainsAny(k, " \t'\"") {
		return "", "", false
	}
	if v != "" && v[0] != ' ' {
		return "", "", false
	}
	return k, strings.TrimSpace(v), true
}

func blockScalar(v string) bool {
	switch v {
	case "|", ">", "|-", ">-", "|+", ">+":
		return true
	}
	return false
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'') {
		return s[1 : len(s)-1]
	}
	return s
}

func makefileCommands(b []byte) []string {
	var out []string
	lines := splitLines(b)
	for i := 0; i < len(lines); i++ {
		if !strings.HasPrefix(lines[i], "\t") {
			continue
		}
		line := lines[i]
		for strings.HasSuffix(line, "\\") && i+1 < len(lines) {
			i++
			line = strings.TrimSuffix(line, "\\") + " " + strings.TrimSpace(lines[i])
		}
		line = strings.TrimLeft(strings.TrimSpace(line), "@-+")
		out = append(out, lineCommands(line)...)
	}
	return out
}

var heredoc = regexp.MustCompile(`<<-?\s*['"]?([A-Za-z_][A-Za-z0-9_]*)['"]?`)

func scriptCommands(b []byte) []string {
	var out []string
	until := ""
	for _, line := range splitLines(b) {
		trimmed := strings.TrimSpace(line)
		if until != "" {
			if trimmed == until {
				until = ""
			}
			continue
		}
		out = append(out, lineCommands(line)...)
		if m := heredoc.FindStringSubmatch(line); m != nil {
			until = m[1]
		}
	}
	return out
}

var shellFences = map[string]bool{"": true, "sh": true, "bash": true, "shell": true, "zsh": true, "console": true, "terminal": true, "shell-session": true, "shellsession": true}

var inlineCode = regexp.MustCompile("`([^`\n]+)`")

func markdownCommands(b []byte) []string {
	var out []string
	fence, lang := "", ""
	for _, line := range splitLines(b) {
		trimmed := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, fence[:1]) == "" {
				fence = ""
				continue
			}
			if !shellFences[lang] {
				continue
			}
			if (lang == "console" || lang == "shell-session" || lang == "shellsession") && !strings.HasPrefix(trimmed, "$ ") {
				continue
			}
			out = append(out, lineCommands(line)...)
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			mark := trimmed[:3]
			n := len(trimmed) - len(strings.TrimLeft(trimmed, mark[:1]))
			fence = strings.Repeat(mark[:1], n)
			info := strings.TrimSpace(trimmed[n:])
			lang = ""
			if words := strings.Fields(info); len(words) > 0 {
				lang = strings.ToLower(words[0])
			}
			continue
		}
		for _, m := range inlineCode.FindAllStringSubmatch(line, -1) {
			span := strings.TrimPrefix(strings.TrimSpace(m[1]), "$ ")
			if len(strings.Fields(span)) < 2 {
				continue
			}
			if cmds := lineCommands(span); len(cmds) > 0 {
				out = append(out, cmds[0])
			}
		}
	}
	return out
}

var separators = regexp.MustCompile(`&&|\|\||;|\||&|\$\(|` + "`")

var wrappers = map[string]bool{"sudo": true, "env": true, "exec": true, "time": true, "nohup": true, "command": true,
	"then": true, "else": true, "do": true, "if": true, "elif": true, "while": true, "until": true, "!": true, "{": true, "(": true}

var builtins = map[string]bool{
	"fi": true, "for": true, "done": true, "case": true, "esac": true, "in": true, "function": true, "select": true,
	"echo": true, "printf": true, "cd": true, "pushd": true, "popd": true, "export": true, "unset": true, "set": true,
	"shift": true, "source": true, "eval": true, "exit": true, "return": true, "local": true, "declare": true,
	"typeset": true, "readonly": true, "alias": true, "unalias": true, "read": true, "wait": true, "trap": true,
	"true": true, "false": true, "let": true, "break": true, "continue": true, "type": true, "hash": true,
	"ulimit": true, "umask": true, "getopts": true, "builtin": true, "help": true, "history": true, "jobs": true,
	"fg": true, "bg": true, "disown": true, "shopt": true, "complete": true, "mapfile": true, "readarray": true,
	"test": true, "}": true, "]]": true, "[[": true, "[": true,
}

var commandName = regexp.MustCompile(`^[a-z][a-z0-9._+-]*$`)

func lineCommands(line string) []string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return nil
	}
	if i := strings.Index(trimmed, " #"); i >= 0 {
		trimmed = trimmed[:i]
	}
	var out []string
	for _, part := range separators.Split(trimmed, -1) {
		words := strings.Fields(part)
		for len(words) > 0 {
			w := strings.TrimLeft(words[0], "({!")
			switch {
			case w == "" || wrappers[w] || w == "$":
				words = words[1:]
				continue
			case strings.Contains(w, "=") && !strings.HasPrefix(w, "-"):
				words = words[1:]
				continue
			}
			break
		}
		if len(words) == 0 {
			continue
		}
		w := strings.TrimLeft(words[0], "({!")
		if !commandName.MatchString(w) || builtins[w] {
			continue
		}
		if w == "docker" && len(words) > 1 && words[1] == "compose" {
			w = "docker compose"
		}
		out = append(out, w)
	}
	return out
}

func dockerfileCommands(b []byte) []string {
	var out []string
	lines := splitLines(b)
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		for strings.HasSuffix(line, "\\") && i+1 < len(lines) {
			i++
			if next := strings.TrimSpace(lines[i]); next != "" && !strings.HasPrefix(next, "#") {
				line = strings.TrimSuffix(line, "\\") + " " + next
			}
		}
		run, ok := strings.CutPrefix(line, "RUN ")
		if !ok {
			continue
		}
		out = append(out, lineCommands(run)...)
		for _, part := range separators.Split(run, -1) {
			words := strings.Fields(part)
			at := slices.IndexFunc(words, func(w string) bool { return w == "install" })
			if at < 1 || words[at-1] != "apt-get" && words[at-1] != "apt" {
				continue
			}
			for _, w := range words[at+1:] {
				w, _, _ = strings.Cut(w, "=")
				if commandName.MatchString(w) && !strings.HasPrefix(w, "lib") {
					out = append(out, w)
				}
			}
		}
	}
	return out
}

func (f *Files) miseTools(b []byte) {
	var doc struct {
		Tools map[string]any `toml:"tools"`
	}
	if toml.Unmarshal(b, &doc) != nil {
		return
	}
	for key, v := range doc.Tools {
		name := key
		if _, id, ok := strings.Cut(key, ":"); ok {
			name = id[strings.LastIndex(id, "/")+1:]
		}
		var version string
		switch v := v.(type) {
		case string:
			version = v
		case []any:
			if len(v) > 0 {
				version, _ = v[0].(string)
			}
		case map[string]any:
			version, _ = v["version"].(string)
		}
		if version == "" {
			continue
		}
		if _, set := f.Versions[toolName(name)]; !set {
			f.Versions[toolName(name)] = Wanted{Version: strings.TrimPrefix(version, "v"), File: "mise.toml"}
		}
	}
}

func usesWords(u Uses) string {
	n := "1 use"
	if u.Count != 1 {
		n = fmt.Sprintf("%d uses", u.Count)
	}
	var where []string
	for i, x := range u.Files {
		if i == 3 {
			where = append(where, plural(len(u.Files)-3, "more file", "more files"))
			break
		}
		where = append(where, x.File+" "+strconv.Itoa(x.Count))
	}
	return n + " · " + strings.Join(where, ", ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func (c *checker) has(k Known) bool {
	if k.Source == FromDebian {
		return slices.Contains(c.sb.Packages, k.Name)
	}
	_, ok := c.sb.Toolchains[k.Name]
	return ok
}

func (c *checker) uses() {
	if !c.sb.Type.Containers() || c.ownImage {
		return
	}
	names := slices.Collect(maps.Keys(c.f.Commands))
	if c.f.Taskfile != "" && c.f.Commands["task"].Count == 0 {
		names = append(names, "task")
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(c.f.Commands[b].Count-c.f.Commands[a].Count, strings.Compare(a, b))
	})
	for _, name := range names {
		k, ok := c.f.Known[name]
		if _, versioned := c.f.Versions[name]; !ok || versioned || c.has(k) || c.covers(k.Name) || name == "go" && c.f.GoMod != "" {
			continue
		}
		u := c.f.Commands[name]
		x := Finding{ID: "uses:" + name, File: c.f.Taskfile, Hash: c.f.hash["uses:"+name], Text: name + ": " + usesWords(u), Tool: toolLabel(name, k.Name)}
		if u.Count == 0 {
			x.Text = name + ": " + c.f.Taskfile + " is run by task"
			x.Says = c.f.Taskfile + " needs it"
		} else {
			x.File = u.Files[0].File
			x.Says, x.Full = runsWords(u)
		}
		x.Also = c.dockerWords(name, k.Name)
		if c.suggest(x, name, k, "latest") && c.out[len(c.out)-1].Fix.Kind == FixOwnTool {
			c.out[len(c.out)-1].Weak = notesOnly(u)
		}
	}
}

func (c *checker) suggest(x Finding, command string, k Known, spec string) bool {
	if c.brought(command, k.Name) {
		return false
	}
	checks := strings.Join(k.Checks, ", ")
	trap := ""
	if k.Trap != "" {
		trap = " (" + k.Trap + ")"
	}
	switch {
	case k.Greyed != "":
		x.Help = k.Name + " in " + k.Source.Title() + trap + ": " + k.Greyed + ". Add as Your Own… sets it up from a release or an address, its files frozen by their hashes."
		x.Fix = Fix{Kind: FixOwnTool, Label: "Add as Your Own…", Tool: k.Name, Why: k.Greyed, Backend: k.Backend}
		x.WhyNot = whyNotWords(k)
	case k.Source == FromDebian:
		x.Help = "The Debian 13 package " + k.Name + trap + ": " + checks + " checks it. Add puts it in the space's packages; new agents get it."
		x.Fix = Fix{Kind: FixAddPackage, Label: "Add " + k.Name, Tool: k.Name}
	case k.Source == FromPicks:
		x.Help = k.Name + " from bento's picks: " + checks + " checks its file. Add puts it in the space's tools; new agents get it."
		x.Fix = Fix{Kind: FixAddTool, Label: "Add " + k.Name, Tool: k.Name, Spec: spec}
	default:
		x.Help = k.Name + " from mise's registry (" + k.Backend + ")" + trap + ": " + checks + " confirms its file. Add freezes its files' hashes in space.yml; new agents get it."
		x.Fix = Fix{Kind: FixFreeze, Label: "Add " + k.Name, Tool: k.Name, Spec: spec, Backend: k.Backend}
	}
	if x.Also != "" {
		x.Help += " " + x.Also
	}
	c.out = append(c.out, x)
	return true
}
