package spacefile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const (
	Dir        = ".bento"
	SharedName = "space.yml"
	LocalName  = "space.local.yml"
)

type Layer int

const (
	Project Layer = iota
	Mine
)

func (l Layer) name() string {
	if l == Mine {
		return LocalName
	}
	return SharedName
}

func (l Layer) Rel() string { return filepath.Join(Dir, l.name()) }

type File struct {
	Config
	Project              Config
	Found, Shared, Local bool
	HasSandbox           bool
	Hash                 string
	Mine                 map[string]bool
	Closed               string
	MineText             []byte
}

func (f File) IsMine(section, key string) bool { return f.Mine[section+"."+key] }

func (f File) AccountMine() bool { return f.Mine["account"] }

func (f File) SandboxTypo() *Error {
	for _, u := range f.Unknown {
		if strings.HasPrefix(u.Key, "sandbox.") {
			return &Error{Path: u.Path, Line: u.Line, Msg: u.Key + " isn't a sandbox key Bento knows", Typo: true}
		}
	}
	return nil
}

func (f File) RunMine() bool { return f.Mine["run"] }

func (f File) RunNameMine() bool { return f.Mine["run-name"] }

func SetAccount(fsys files.FS, root string, l Layer, name string) error {
	return setTop(fsys, root, l, "account", name, func(c Config) string { return c.Account })
}

func SetRun(fsys files.FS, root string, l Layer, command string) error {
	return setTop(fsys, root, l, "run", command, func(c Config) string { return c.Run })
}

func SetRunName(fsys files.FS, root string, l Layer, name string) error {
	return setTop(fsys, root, l, "run-name", name, func(c Config) string { return c.RunName })
}

func (f File) IconMine() bool   { return f.Mine["icon"] }
func (f File) ColourMine() bool { return f.Mine["colour"] }

func SetIcon(fsys files.FS, root string, l Layer, icon string) error {
	return setTop(fsys, root, l, "icon", icon, func(c Config) string { return c.Icon })
}

func SetColour(fsys files.FS, root string, l Layer, colour string) error {
	return setTop(fsys, root, l, "colour", colour, func(c Config) string { return c.Colour })
}

func setTop(fsys files.FS, root string, l Layer, key, value string, read func(Config) string) error {
	if st, err := fsys.Stat(root); err != nil || !st.IsDir() {
		return &Error{Path: root, Msg: "repository directory not found"}
	}
	value = strings.TrimSpace(value)
	if l == Mine && value != "" {
		if b, err := ReadIn(fsys, root, filepath.Join(root, Project.Rel())); err == nil {
			if c, err := Parse(Project.Rel(), b); err == nil && read(c) == value {
				value = ""
			}
		}
	}
	if err := editTop(fsys, root, l, key, value, read); err != nil {
		return err
	}
	if l == Project {
		return editTop(fsys, root, Mine, key, "", read)
	}
	return nil
}

func editTop(fsys files.FS, root string, l Layer, key, value string, read func(Config) string) error {
	rel := l.Rel()
	path, err := layerFile(root, l)
	if err != nil {
		return err
	}
	b, err := ReadIn(fsys, root, path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return &Error{Path: rel, Msg: err.Error(), Err: err}
	}
	exists := err == nil
	src := string(b)
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return &Error{Path: rel, Msg: "can't edit a file that doesn't read"}
	}
	lines := strings.SplitAfter(src, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	if n := len(lines); n > 0 && !strings.HasSuffix(lines[n-1], "\n") {
		lines[n-1] += "\n"
	}
	k, v := find(rootOf(&doc), key)
	var out string
	switch {
	case k != nil && v.Kind != yaml.ScalarNode:
		return &Error{Path: rel, Msg: fmt.Sprintf("can't edit %s automatically; change it in the file", key)}
	case k != nil && value == "":
		out = join(lines[:k.Line-1], "", lines[k.Line:])
	case k != nil:
		out = join(lines[:k.Line-1], render(key, str(value), 0), lines[k.Line:])
	case value == "":
		return nil
	default:
		add := render(key, str(value), 0)
		at := 0
		for at < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[at]), "#") {
			at++
		}
		if at < len(lines) && strings.TrimSpace(lines[at]) == "" {
			at++
		}
		out = join(lines[:at], add+"\n", lines[at:])
		if at == len(lines) {
			out = join(lines, add, nil)
		}
	}
	if out == src || !exists && strings.TrimSpace(out) == "" {
		return nil
	}
	c, err := Parse(rel, []byte(out))
	if err != nil {
		return fmt.Errorf("can't edit %s automatically: %w", rel, err)
	}
	if read(c) != value {
		return &Error{Path: rel, Msg: "can't edit " + key + " automatically; change it in the file"}
	}
	if err := onlySet(l, b, []byte(out), []string{key}); err != nil {
		return err
	}
	if err := EnsureGitignore(fsys, root); err != nil {
		return err
	}
	if err := writeOwn(fsys, root, path, []byte(out), []string{key}); err != nil {
		return &Error{Path: rel, Msg: err.Error(), Err: err}
	}
	return nil
}

func Read(fsys files.FS, root string) (File, error) {
	texts, err := ReadTexts(fsys, root)
	if err != nil {
		return File{}, err
	}
	return FromTexts(root, texts)
}

func ReadRaw(fsys files.FS, root string) (File, error) {
	texts, err := ReadTexts(fsys, root)
	if err != nil {
		return File{}, err
	}
	return FromText(texts[Project], texts[Mine])
}

type Texts [2][]byte

func ReadTexts(fsys files.FS, root string) (Texts, error) {
	var texts Texts
	for _, l := range []Layer{Project, Mine} {
		p := LayerPath(fsys, root, l)
		if p == "" {
			continue
		}
		b, err := ReadIn(fsys, root, p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return Texts{}, &Error{Path: l.Rel(), Msg: err.Error(), Err: err}
		}
		if b == nil {
			b = []byte{}
		}
		texts[l] = b
	}
	return texts, nil
}

func FromTexts(root string, texts Texts) (File, error) {
	if texts[Project] == nil || len(Held(root)) == 0 {
		return FromText(texts[Project], texts[Mine])
	}
	return fromText(texts[Project], texts[Mine], func(doc *yaml.Node) string { return holdDoc(root, doc) }, Held(root))
}

func FromText(project, mine []byte) (File, error) {
	return fromText(project, mine, nil, nil)
}

func fromText(project, mine []byte, hold func(*yaml.Node) string, heldKeys map[string]string) (File, error) {
	var f File
	docs := make([]*yaml.Node, 2)
	var rules [2][]core.MCPToolRule
	var unknown [2][]Unknown
	h := sha256.New()
	for _, l := range []Layer{Project, Mine} {
		b := project
		if l == Mine {
			b = mine
		}
		if b == nil {
			continue
		}
		fmt.Fprintf(h, "%d:%d:", l, len(b))
		h.Write(b)
		var hook func(*yaml.Node)
		if l == Project && hold != nil {
			hook = func(doc *yaml.Node) { f.Closed = hold(doc) }
			for _, k := range sortedKeys(heldKeys) {
				fmt.Fprintf(h, "held:%s=%s;", k, heldKeys[k])
			}
		}
		doc, c, err := parseWith(l.Rel(), b, hook)
		if err != nil {
			return f, err
		}
		if l == Project {
			dropPersonalOnly(doc)
			c.Sandbox.Edits = core.EditsAsk
		}
		docs[l] = doc
		rules[l] = c.MCP.Rules
		unknown[l] = c.Unknown
		f.Found = true
		if _, sec := find(rootOf(doc), "sandbox"); sec != nil && len(sec.Content) > 0 {
			f.HasSandbox = true
		}
		if l == Project {
			f.Shared, f.Project = true, c
		} else {
			f.Local, f.MineText = true, b
		}
	}
	f.Hash = hex.EncodeToString(h.Sum(nil))
	f.Mine = map[string]bool{}
	merged := merge(docs[Project], docs[Mine], f.Mine)
	c, err := decoder{rel: Mine.Rel()}.config(merged)
	if err != nil {
		var e *Error
		if errors.As(err, &e) {
			e.Line = 0
			e.Msg += " (with " + Project.Rel() + ")"
		}
		return f, err
	}
	f.Config = c
	f.MCP.Rules = append(slices.Clone(rules[Project]), rules[Mine]...)
	f.Unknown = append(slices.Clone(unknown[Project]), unknown[Mine]...)
	return f, nil
}

var PersonalOnly = []string{"other-spaces", "edits-and-commands"}

func dropPersonalOnly(doc *yaml.Node) {
	_, sec := find(rootOf(doc), "sandbox")
	if sec == nil || sec.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(sec.Content); {
		if slices.Contains(PersonalOnly, sec.Content[i].Value) {
			sec.Content = append(sec.Content[:i], sec.Content[i+2:]...)
			continue
		}
		i += 2
	}
}

func Parse(rel string, b []byte) (Config, error) {
	_, c, err := parse(rel, b)
	return c, err
}

func parse(rel string, b []byte) (*yaml.Node, Config, error) {
	return parseWith(rel, b, nil)
}

func parseWith(rel string, b []byte, hook func(*yaml.Node)) (*yaml.Node, Config, error) {
	if line := conflictLine(b); line > 0 {
		return nil, Config{}, &Error{Path: rel, Line: line, Msg: "a merge conflict starts here: resolve it in the file", Conflict: true}
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		line := 0
		msg := strings.TrimPrefix(err.Error(), "yaml: ")
		if _, err := fmt.Sscanf(msg, "line %d:", &line); err == nil {
			if i := strings.Index(msg, ": "); i >= 0 {
				msg = msg[i+2:]
			}
		}
		return nil, Config{}, &Error{Path: rel, Line: line, Msg: msg}
	}
	if m := mergeKey(&doc); m != nil {
		return nil, Config{}, &Error{Path: rel, Line: m.Line, Msg: "a YAML merge (<<) isn't read here: write its keys out"}
	}
	if hook != nil {
		hook(&doc)
	}
	c, err := decoder{rel: rel}.config(&doc)
	return &doc, c, err
}

func conflictLine(b []byte) int {
	for i, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "<<<<<<< ") || l == "<<<<<<<" || strings.HasPrefix(l, ">>>>>>> ") || strings.TrimRight(l, "\r") == "=======" {
			return i + 1
		}
	}
	return 0
}

func rootOf(doc *yaml.Node) *yaml.Node {
	if doc == nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil
	}
	return doc.Content[0]
}

func find(m *yaml.Node, key string) (k, v *yaml.Node) {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i], m.Content[i+1]
		}
	}
	return nil, nil
}

func merge(project, personal *yaml.Node, mine map[string]bool) *yaml.Node {
	out := mapping()
	if p := rootOf(project); p != nil {
		for i := 0; i+1 < len(p.Content); i += 2 {
			sec := *p.Content[i+1]
			sec.Content = append([]*yaml.Node(nil), sec.Content...)
			out.Content = append(out.Content, p.Content[i], &sec)
		}
	}
	l := rootOf(personal)
	if l == nil {
		return out
	}
	for i := 0; i+1 < len(l.Content); i += 2 {
		name, sec := l.Content[i].Value, l.Content[i+1]
		_, into := find(out, name)
		if into == nil || into.Kind != yaml.MappingNode || sec.Kind != yaml.MappingNode {
			if into != nil {
				for j := 0; j+1 < len(out.Content); j += 2 {
					if out.Content[j].Value == name {
						out.Content[j+1] = sec
					}
				}
			} else {
				out.Content = append(out.Content, l.Content[i], sec)
			}
		} else {
			for j := 0; j+1 < len(sec.Content); j += 2 {
				key := sec.Content[j].Value
				replaced := false
				for x := 0; x+1 < len(into.Content); x += 2 {
					if into.Content[x].Value != key {
						continue
					}
					replaced = true
					if name == "mcp" && key == "servers" && into.Content[x+1].Kind == yaml.MappingNode && sec.Content[j+1].Kind == yaml.MappingNode {
						into.Content[x+1] = mergeServers(into.Content[x+1], sec.Content[j+1])
						continue
					}
					if name == "sandbox" && into.Content[x+1].Kind == yaml.MappingNode && sec.Content[j+1].Kind == yaml.MappingNode {
						into.Content[x+1] = mergeKeys(into.Content[x+1], sec.Content[j+1])
						continue
					}
					into.Content[x], into.Content[x+1] = sec.Content[j], sec.Content[j+1]
				}
				if !replaced {
					into.Content = append(into.Content, sec.Content[j], sec.Content[j+1])
				}
			}
		}
		if sec.Kind == yaml.MappingNode {
			for j := 0; j+1 < len(sec.Content); j += 2 {
				mine[name+"."+sec.Content[j].Value] = true
			}
		} else {
			mine[name] = true
		}
	}
	return out
}

func mergeServers(base, over *yaml.Node) *yaml.Node {
	out := *base
	out.Content = append([]*yaml.Node(nil), base.Content...)
	for j := 0; j+1 < len(over.Content); j += 2 {
		i := 0
		for ; i+1 < len(out.Content); i += 2 {
			if out.Content[i].Value != over.Content[j].Value {
				continue
			}
			a, b := serverMapping(out.Content[i+1]), serverMapping(over.Content[j+1])
			if a != nil && b != nil {
				out.Content[i+1] = mergeKeys(a, b)
			} else {
				out.Content[i+1] = over.Content[j+1]
			}
			break
		}
		if i+1 >= len(out.Content) {
			out.Content = append(out.Content, over.Content[j], over.Content[j+1])
		}
	}
	return &out
}

func serverMapping(n *yaml.Node) *yaml.Node {
	switch {
	case n.Kind == yaml.MappingNode:
		return n
	case n.Kind == yaml.ScalarNode && n.Tag != "!!null":
		m := mapping()
		put(m, "through", n)
		return m
	}
	return nil
}

func mergeKeys(base, over *yaml.Node) *yaml.Node {
	out := *base
	out.Content = append([]*yaml.Node(nil), base.Content...)
	for j := 0; j+1 < len(over.Content); j += 2 {
		i := 0
		for ; i+1 < len(out.Content); i += 2 {
			if out.Content[i].Value == over.Content[j].Value {
				out.Content[i+1] = over.Content[j+1]
				break
			}
		}
		if i+1 >= len(out.Content) {
			out.Content = append(out.Content, over.Content[j], over.Content[j+1])
		}
	}
	return &out
}

const (
	KeyTools          = "/tools"
	KeyPackages       = "/packages"
	KeyFrozen         = "/frozen"
	KeyFrozenPackages = "/frozen-packages"
)

func ChangedKeys(a, b core.Sandbox) []string {
	va, vb := sandboxValues(a), sandboxValues(b)
	var out []string
	for _, k := range sandboxKeys {
		if text(k, va[k]) != text(k, vb[k]) {
			out = append(out, k)
		}
	}
	if !maps.Equal(a.Toolchains, b.Toolchains) {
		out = append(out, KeyTools)
	}
	if !slices.Equal(a.Packages, b.Packages) {
		out = append(out, KeyPackages)
	}
	if !reflect.DeepEqual(a.Frozen, b.Frozen) {
		out = append(out, KeyFrozen)
	}
	if !reflect.DeepEqual(a.FrozenPackages, b.FrozenPackages) {
		out = append(out, KeyFrozenPackages)
	}
	return out
}

func text(key string, v *yaml.Node) string {
	if v == nil {
		return ""
	}
	return render(key, v, 0)
}

func SetSandbox(fsys files.FS, root string, l Layer, sb core.Sandbox, keys []string) error {
	if l == Project {
		var mine []string
		keys = slices.DeleteFunc(slices.Clone(keys), func(k string) bool {
			if slices.Contains(PersonalOnly, k) {
				mine = append(mine, k)
				return true
			}
			return false
		})
		if len(mine) > 0 {
			if err := SetSandbox(fsys, root, Mine, sb, mine); err != nil {
				return err
			}
			if len(keys) == 0 {
				return nil
			}
		}
	}
	vals := sandboxValues(sb)
	set := map[string]*yaml.Node{}
	for _, k := range keys {
		switch k {
		case KeyTools:
			if err := setToolchains(fsys, root, l, sb.Toolchains); err != nil {
				return err
			}
			continue
		case KeyPackages:
			if err := setPackages(fsys, root, l, sb.Packages); err != nil {
				return err
			}
			continue
		case KeyFrozen:
			if err := setFrozenAll(fsys, root, l, sb.Frozen); err != nil {
				return err
			}
			continue
		case KeyFrozenPackages:
			if err := SetFrozenPackages(fsys, root, l, sb.FrozenPackages); err != nil {
				return err
			}
			continue
		}
		set[k] = vals[k]
	}
	if len(keys) > 0 && len(set) == 0 {
		return nil
	}
	read := func(c Config) map[string]*yaml.Node { return sandboxValues(c.Sandbox) }
	if l == Mine {
		read = offOverProject(fsys, root, set, read)
	}
	return write(fsys, root, l, "sandbox", set, read)
}

func setToolchains(fsys files.FS, root string, l Layer, want map[string]string) error {
	read := func(l Layer) map[string]string {
		out := map[string]string{}
		p, _ := layerFile(root, l)
		b, _ := ReadIn(fsys, root, p)
		for k, at := range Lookup(b, "tools.*") {
			var v string
			if yaml.Unmarshal([]byte(at.Text), &v) != nil {
				v = at.Text
			}
			out[SplitPath(k)[1]] = v
		}
		return out
	}
	here, project := read(l), read(Project)
	names := slices.Sorted(maps.Keys(want))
	for name := range here {
		if _, ok := want[name]; !ok {
			names = append(names, name)
		}
	}
	if l == Mine {
		for name := range project {
			if _, ok := want[name]; !ok {
				return &Error{Path: l.Rel(), Msg: "tools." + name + " is the team's: remove it for The team, in " + SharedName}
			}
		}
	}
	for _, name := range names {
		spec, ok := want[name]
		path := JoinPath("tools", name)
		text := ""
		if ok && !(l == Mine && project[name] == spec) {
			text = strconv.Quote(spec)
		}
		if old, had := here[name]; had == (text != "") && old == spec {
			continue
		}
		if err := SetValue(fsys, root, l, path, text); err != nil {
			return err
		}
	}
	if l == Project {
		for name := range read(Mine) {
			if err := SetValue(fsys, root, Mine, JoinPath("tools", name), ""); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

func SetFrozen(fsys files.FS, root string, l Layer, name string, ft *core.FrozenTool) error {
	path := JoinPath("frozen", name)
	if ft == nil {
		return SetValue(fsys, root, l, path, "")
	}
	b, err := yaml.Marshal(frozenNode(*ft))
	if err != nil {
		return err
	}
	return SetValue(fsys, root, l, path, string(b))
}

func setFrozenAll(fsys files.FS, root string, l Layer, want map[string]core.FrozenTool) error {
	f, err := Read(fsys, root)
	if err != nil {
		return err
	}
	have := f.Sandbox.Frozen
	for _, name := range slices.Sorted(maps.Keys(want)) {
		ft := want[name]
		if old, ok := have[name]; ok && reflect.DeepEqual(old, ft) {
			continue
		}
		if err := SetFrozen(fsys, root, l, name, &ft); err != nil {
			return err
		}
	}
	for _, name := range slices.Sorted(maps.Keys(have)) {
		if _, ok := want[name]; !ok {
			if err := SetFrozen(fsys, root, l, name, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func SetFrozenPackages(fsys files.FS, root string, l Layer, fp *core.FrozenPackages) error {
	if fp == nil {
		return SetValue(fsys, root, l, "frozen-packages", "")
	}
	b, err := yaml.Marshal(frozenPackagesNode(*fp))
	if err != nil {
		return err
	}
	return SetValue(fsys, root, l, "frozen-packages", string(b))
}

func frozenPackagesNode(fp core.FrozenPackages) *yaml.Node {
	m := mapping()
	put(m, "snapshot", str(fp.Snapshot))
	for _, name := range slices.Sorted(maps.Keys(fp.Packages)) {
		p := fp.Packages[name]
		pm := mapping()
		put(pm, "version", str(p.Version))
		sm := flow(mapping())
		for _, arch := range slices.Sorted(maps.Keys(p.SHA256)) {
			put(sm, arch, str(p.SHA256[arch]))
		}
		put(pm, "sha256", sm)
		put(m, name, pm)
	}
	return m
}

func frozenNode(ft core.FrozenTool) *yaml.Node {
	m := mapping()
	put(m, "for", str(ft.For))
	put(m, "version", str(ft.Version))
	if ft.Backend != "" {
		put(m, "backend", str(ft.Backend))
	}
	if o := ft.Own; o != nil {
		om := mapping()
		put(om, "source", str(o.Source))
		if o.Bin != "" {
			put(om, "bin", str(o.Bin))
		}
		if o.BinPath != "" {
			put(om, "bin-path", str(o.BinPath))
		}
		if o.Strip > 0 {
			put(om, "strip", num(o.Strip))
		}
		if o.AlsoAt != "" {
			put(om, "also-at", str(o.AlsoAt))
		}
		if o.SignIn != "" {
			put(om, "sign-in", str(o.SignIn))
		}
		if o.Header != "" {
			put(om, "header", str(o.Header))
		}
		if o.VersionList != "" {
			put(om, "version-list-url", str(o.VersionList))
			if o.VersionRegex != "" {
				put(om, "version-regex", str(o.VersionRegex))
			}
			if o.VersionJSONPath != "" {
				put(om, "version-json-path", str(o.VersionJSONPath))
			}
		}
		put(m, "own", om)
	}
	if len(ft.Files) > 0 {
		fm := mapping()
		for _, p := range slices.Sorted(maps.Keys(ft.Files)) {
			f := flow(mapping())
			put(f, "url", str(ft.Files[p].URL))
			put(f, "checksum", str(ft.Files[p].Checksum))
			put(fm, p, f)
		}
		put(m, "files", fm)
	}
	if g := ft.Graph; g != nil {
		gm := mapping()
		put(gm, "digest", str(g.Digest))
		put(gm, "manifest", block(g.Manifest))
		put(gm, "lock", block(g.Lock))
		if len(g.Needs) > 0 {
			seq := &yaml.Node{Kind: yaml.SequenceNode}
			for _, n := range g.Needs {
				nm := flow(mapping())
				put(nm, "command", str(n.Command))
				if n.Range != "" {
					put(nm, "range", str(n.Range))
				}
				if n.For != "" {
					put(nm, "for", str(n.For))
				}
				seq.Content = append(seq.Content, nm)
			}
			put(gm, "needs", seq)
		}
		if g.Script != "" {
			put(gm, "script", block(g.Script))
		}
		put(m, "graph", gm)
	}
	if g := ft.GoMod; g != nil {
		gm := mapping()
		put(gm, "module", str(g.Module))
		put(gm, "sum", str(g.Sum))
		put(gm, "mod-sum", str(g.ModSum))
		if g.Go != "" {
			put(gm, "go", str(g.Go))
		}
		if g.GoSum != "" {
			put(gm, "go-sum", block(g.GoSum))
		}
		put(m, "go-mod", gm)
	}
	return m
}

func block(s string) *yaml.Node {
	n := str(s)
	n.Style = yaml.LiteralStyle
	return n
}

func setPackages(fsys files.FS, root string, l Layer, want []string) error {
	text := ""
	if len(want) > 0 {
		quoted := make([]string, len(want))
		for i, p := range want {
			quoted[i] = strconv.Quote(p)
		}
		text = "[" + strings.Join(quoted, ", ") + "]"
	}
	if l == Mine && text != "" {
		if b, err := ReadIn(fsys, root, filepath.Join(root, Project.Rel())); err == nil {
			if at, ok := Lookup(b, "packages")["packages"]; ok && SameValue(at.Text, text) {
				text = ""
			}
		}
	}
	if err := SetValue(fsys, root, l, "packages", text); err != nil {
		return err
	}
	if l == Project {
		return SetValue(fsys, root, Mine, "packages", "")
	}
	return nil
}

func offOverProject(fsys files.FS, root string, set map[string]*yaml.Node, read func(Config) map[string]*yaml.Node) func(Config) map[string]*yaml.Node {
	b, err := ReadIn(fsys, root, filepath.Join(root, Project.Rel()))
	if err != nil {
		return read
	}
	project, err := Parse(Project.Rel(), b)
	if err != nil {
		return read
	}
	off := map[string]*yaml.Node{}
	if v, ok := set["allow-sudo"]; ok && v == nil && project.Sandbox.AllowSudo {
		off["allow-sudo"] = scalar("false", "!!bool")
	}
	if v, ok := set["extras"]; ok && v == nil && len(project.Sandbox.Extras) > 0 {
		off["extras"] = flow(list(nil))
	}
	if len(off) == 0 {
		return read
	}
	maps.Copy(set, off)
	return func(c Config) map[string]*yaml.Node {
		v := read(c)
		for k, n := range off {
			if v[k] == nil {
				v[k] = n
			}
		}
		return v
	}
}

func SetAgent(fsys files.FS, root string, l Layer, a Agent) error {
	vals := agentValues(a)
	return write(fsys, root, l, "agent", map[string]*yaml.Node{"command": vals["command"], "dir": vals["dir"]}, func(c Config) map[string]*yaml.Node { return agentValues(c.Agent) })
}

func SetEffort(fsys files.FS, root string, l Layer, effort string) error {
	return write(fsys, root, l, "agent", map[string]*yaml.Node{"effort": agentValues(Agent{Effort: effort})["effort"]}, func(c Config) map[string]*yaml.Node { return agentValues(c.Agent) })
}

func SetWorktree(fsys files.FS, root string, l Layer, w Worktree, keys []string) error {
	vals := worktreeValues(w)
	set := map[string]*yaml.Node{}
	for _, k := range keys {
		set[k] = vals[k]
	}
	return write(fsys, root, l, "worktree", set, func(c Config) map[string]*yaml.Node { return worktreeValues(c.Worktree) })
}

func SetMCP(fsys files.FS, root string, l Layer, m core.MCPSettings, keys []string) error {
	switches := func(c Config) map[string]*yaml.Node {
		return mcpValues(core.MCPSettings{Through: c.MCP.Through, NoHold: c.MCP.NoHold})
	}
	vals := mcpValues(core.MCPSettings{Through: m.Through, NoHold: m.NoHold})
	set := map[string]*yaml.Node{}
	servers := false
	for _, k := range keys {
		if k == "servers" {
			servers = true
			continue
		}
		set[k] = vals[k]
	}
	if len(set) > 0 {
		if err := write(fsys, root, l, "mcp", set, switches); err != nil {
			return err
		}
	}
	if !servers {
		return nil
	}
	if err := editMCP(fsys, root, l, func(c *core.MCPSettings) { c.Servers = maps.Clone(m.Servers) }); err != nil {
		return err
	}
	if l == Project {
		return editMCP(fsys, root, Mine, func(c *core.MCPSettings) { c.Servers = nil })
	}
	return nil
}

func SetMCPRules(fsys files.FS, root string, l Layer, rules []core.MCPToolRule) error {
	set := func(gone bool) func(c *core.MCPSettings) {
		return func(c *core.MCPSettings) {
			for _, r := range rules {
				c.Rules = slices.DeleteFunc(c.Rules, func(x core.MCPToolRule) bool {
					return !x.Hold && x.Server == r.Server && x.Tool == r.Tool && (r.Tool != "" || x.Group == r.Group)
				})
				if gone || r.Rule == core.MCPRuleMark {
					continue
				}
				r.Problem, r.Raw, r.Hold = "", "", false
				c.Rules = append(c.Rules, r)
			}
		}
	}
	if err := editMCP(fsys, root, l, set(false)); err != nil {
		return err
	}
	if l == Project {
		return editMCP(fsys, root, Mine, set(true))
	}
	return nil
}

func editMCP(fsys files.FS, root string, l Layer, change func(*core.MCPSettings)) error {
	if st, err := fsys.Stat(root); err != nil || !st.IsDir() {
		return &Error{Path: root, Msg: "repository directory not found"}
	}
	path, err := layerFile(root, l)
	if err != nil {
		return err
	}
	b, err := ReadIn(fsys, root, path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return &Error{Path: l.Rel(), Msg: err.Error(), Err: err}
	}
	c, err := Parse(l.Rel(), b)
	if err != nil {
		return fmt.Errorf("can't edit %s automatically: %w", l.Rel(), err)
	}
	m := c.MCP
	m.Rules = slices.Clone(m.Rules)
	change(&m)
	vals := mcpValues(m)
	set := map[string]*yaml.Node{}
	for _, k := range []string{"read-only", "not-marked", "destructive", "servers"} {
		set[k] = vals[k]
	}
	return edit(fsys, root, l, "mcp", set, func(c Config) map[string]*yaml.Node { return mcpValues(c.MCP) })
}

func write(fsys files.FS, root string, l Layer, section string, set map[string]*yaml.Node, read func(Config) map[string]*yaml.Node) error {
	if st, err := fsys.Stat(root); err != nil || !st.IsDir() {
		return &Error{Path: root, Msg: "repository directory not found"}
	}
	if l == Mine {
		if b, err := ReadIn(fsys, root, filepath.Join(root, Project.Rel())); err == nil {
			if c, err := Parse(Project.Rel(), b); err == nil {
				project := read(c)
				for k, v := range set {
					if section == "sandbox" && slices.Contains(PersonalOnly, k) {
						continue
					}
					if text(k, v) == text(k, project[k]) {
						set[k] = nil
						continue
					}
					if section == "sandbox" {
						set[k] = withoutProjects(v, project[k])
					}
				}
			}
		}
	}
	if err := edit(fsys, root, l, section, set, read); err != nil {
		return err
	}
	if l == Project {
		gone := map[string]*yaml.Node{}
		for k := range set {
			gone[k] = nil
		}
		return edit(fsys, root, Mine, section, gone, read)
	}
	return nil
}

func withoutProjects(v, project *yaml.Node) *yaml.Node {
	if v == nil || project == nil || v.Kind != yaml.MappingNode || project.Kind != yaml.MappingNode {
		return v
	}
	out := *v
	out.Content = nil
	for i := 0; i+1 < len(v.Content); i += 2 {
		name := v.Content[i].Value
		_, theirs := find(project, name)
		if theirs != nil && text(name, theirs) == text(name, v.Content[i+1]) {
			continue
		}
		out.Content = append(out.Content, v.Content[i], v.Content[i+1])
	}
	if len(out.Content) == 0 {
		return nil
	}
	return &out
}

func edit(fsys files.FS, root string, l Layer, section string, set map[string]*yaml.Node, read func(Config) map[string]*yaml.Node) error {
	rel := l.Rel()
	path, err := layerFile(root, l)
	if err != nil {
		return err
	}
	b, err := ReadIn(fsys, root, path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return &Error{Path: rel, Msg: err.Error(), Err: err}
	}
	exists := err == nil
	src := string(b)
	out := src
	for _, key := range sectionKeys(section) {
		v, ok := set[key]
		if !ok {
			continue
		}
		if out, err = setKey(out, section, key, v); err != nil {
			return &Error{Path: rel, Msg: err.Error(), Err: err}
		}
	}
	if out == src || !exists && strings.TrimSpace(out) == "" {
		return nil
	}
	c, err := Parse(rel, []byte(out))
	if err != nil {
		return fmt.Errorf("can't edit %s automatically: %w", rel, err)
	}
	got := read(c)
	keys := make([]string, 0, len(set))
	for k, v := range set {
		if text(k, got[k]) != text(k, v) {
			return &Error{Path: rel, Msg: fmt.Sprintf("can't edit %s.%s automatically; change it in the file", section, k)}
		}
		keys = append(keys, JoinPath(section, k))
	}
	slices.Sort(keys)
	if err := onlySet(l, b, []byte(out), keys); err != nil {
		return err
	}
	if err := EnsureGitignore(fsys, root); err != nil {
		return err
	}
	if err := writeOwn(fsys, root, path, []byte(out), keys); err != nil {
		return &Error{Path: rel, Msg: err.Error(), Err: err}
	}
	return nil
}

func setKey(src, section, key string, v *yaml.Node) (string, error) {
	return setPath(src, []string{section, key}, v)
}

func blockEnd(lines []string, line, indent int) int {
	end := line
	for i := line; i < len(lines); i++ {
		t := strings.TrimRight(lines[i], "\r\n")
		if strings.TrimSpace(t) == "" {
			continue
		}
		if len(t)-len(strings.TrimLeft(t, " ")) <= indent {
			break
		}
		end = i + 1
	}
	return end
}

func join(before []string, mid string, after []string) string {
	return strings.Join(before, "") + mid + strings.Join(after, "")
}

func stripComments(s string) string {
	var b strings.Builder
	for _, l := range strings.Split(s, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), "#") {
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}

const gitignoreContent = "# Written by the app: personal space settings stay out of git.\n*.local.toml\n*.local.yml\n.gitignore\n"

func EnsureGitignore(fsys files.FS, root string) error {
	rel := filepath.Join(Dir, ".gitignore")
	path := filepath.Join(root, rel)
	b, err := ReadIn(fsys, root, path)
	switch {
	case err == nil && bytes.Contains(b, []byte("*.local.yml")):
		return nil
	case err == nil && !bytes.HasPrefix(b, []byte("# Written by the app")):
		return nil
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return &Error{Path: rel, Msg: err.Error(), Err: err}
	}
	if err := ReplaceIn(fsys, root, path, []byte(gitignoreContent)); err != nil {
		return &Error{Path: rel, Msg: err.Error(), Err: err}
	}
	return nil
}

func WriteAtomic(fsys files.FS, path string, b []byte) error {
	return writeOwn(fsys, "", path, b, nil)
}

func WriteIn(fsys files.FS, root, path string, b []byte) error {
	return writeOwn(fsys, root, path, b, nil)
}

func writeOwn(fsys files.FS, root, path string, b []byte, set []string) error {
	before, _ := ReadIn(fsys, root, path)
	if err := ReplaceIn(fsys, root, path, b); err != nil {
		return err
	}
	if _, carried := fsys.(carriedFS); !carried {
		noteOwn(path, before, b, set)
	}
	return nil
}

func Carried(fsys files.FS) files.FS {
	if _, ok := fsys.(carriedFS); ok {
		return fsys
	}
	return carriedFS{fsys}
}

type carriedFS struct{ files.FS }

func WriteNew(fsys files.FS, root string, l Layer, header string, c Config) error {
	path, err := layerFile(root, l)
	if err != nil {
		return err
	}
	if there, err := ExistsIn(fsys, root, path); there || err != nil {
		if err != nil {
			return &Error{Path: l.Rel(), Msg: err.Error(), Err: err}
		}
		return nil
	}
	b := Render(header, c)
	if len(bytes.TrimSpace(stripCommentBytes(b))) == 0 {
		return nil
	}
	if _, err := Parse(l.Rel(), b); err != nil {
		return err
	}
	if err := EnsureGitignore(fsys, root); err != nil {
		return err
	}
	return WriteIn(fsys, root, path, b)
}

func stripCommentBytes(b []byte) []byte { return []byte(stripComments(string(b))) }

func mergeKey(n *yaml.Node) *yaml.Node {
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			if k := n.Content[i]; k.Kind == yaml.ScalarNode && k.ShortTag() == "!!merge" {
				return k
			}
		}
	}
	for _, c := range n.Content {
		if m := mergeKey(c); m != nil {
			return m
		}
	}
	return nil
}
