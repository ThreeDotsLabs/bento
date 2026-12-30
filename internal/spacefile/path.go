package spacefile

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

func SplitPath(path string) []string {
	var out []string
	var b strings.Builder
	quoted, escaped := false, false
	for _, r := range path {
		switch {
		case escaped:
			b.WriteRune(r)
			escaped = false
		case r == '\\' && quoted:
			escaped = true
		case r == '"':
			quoted = !quoted
		case r == '.' && !quoted:
			out = append(out, b.String())
			b.Reset()
		default:
			b.WriteRune(r)
		}
	}
	return append(out, b.String())
}

func JoinPath(parts ...string) string {
	q := make([]string, len(parts))
	for i, p := range parts {
		if strings.ContainsAny(p, `."\`) {
			p = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(p) + `"`
		}
		q[i] = p
	}
	return strings.Join(q, ".")
}

func RoundTrips(key string) bool { return JoinPath(SplitPath(key)...) == key }

type At struct {
	Text string
	Line int
}

func Lookup(b []byte, pattern string) map[string]At {
	return ParseDoc(b).Lookup(pattern)
}

type Doc struct {
	root *yaml.Node
}

func ParseDoc(b []byte) Doc {
	var doc yaml.Node
	if yaml.Unmarshal(b, &doc) != nil {
		return Doc{}
	}
	return Doc{root: rootOf(&doc)}
}

func (d Doc) Lookup(pattern string) map[string]At {
	out := map[string]At{}
	if d.root == nil {
		return out
	}
	var walk func(m *yaml.Node, rest, at []string)
	walk = func(m *yaml.Node, rest, at []string) {
		if oneWordServer(m, at) && len(rest) == 1 && (rest[0] == "*" || rest[0] == "through") {
			out[JoinPath(append(slices.Clone(at), "through")...)] = At{Text: FlowText(m), Line: m.Line}
			return
		}
		if m == nil || m.Kind != yaml.MappingNode {
			return
		}
		for i := 0; i+1 < len(m.Content); i += 2 {
			k, v := m.Content[i], m.Content[i+1]
			if rest[0] != "*" && rest[0] != k.Value {
				continue
			}
			here := append(slices.Clone(at), k.Value)
			if len(rest) == 1 {
				out[JoinPath(here...)] = At{Text: FlowText(v), Line: k.Line}
				continue
			}
			walk(v, rest[1:], here)
		}
	}
	walk(d.root, SplitPath(pattern), nil)
	return out
}

func oneWordServer(n *yaml.Node, at []string) bool {
	return n != nil && n.Kind == yaml.ScalarNode && n.Tag != "!!null" && len(at) == 3 && at[0] == "mcp" && at[1] == "servers"
}

func FlowText(n *yaml.Node) string {
	if n == nil {
		return ""
	}
	c := flowCopy(n)
	b, err := yaml.Marshal(c)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(string(b), "\n")
}

func flowCopy(n *yaml.Node) *yaml.Node {
	c := *n
	c.HeadComment, c.LineComment, c.FootComment = "", "", ""
	switch c.Kind {
	case yaml.MappingNode, yaml.SequenceNode:
		c.Style = yaml.FlowStyle
	case yaml.ScalarNode:
		if c.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
			c.Style = yaml.DoubleQuotedStyle
		}
	}
	c.Content = make([]*yaml.Node, len(n.Content))
	for i, x := range n.Content {
		c.Content[i] = flowCopy(x)
	}
	return &c
}

func ParseValue(text string) (*yaml.Node, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return nil, fmt.Errorf("not a value: %s", strings.TrimPrefix(err.Error(), "yaml: "))
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}
	return doc.Content[0], nil
}

func SameValue(a, b string) bool {
	x, xok := ValueOf(a)
	y, yok := ValueOf(b)
	if !xok || !yok {
		return a == b
	}
	return reflect.DeepEqual(x, y)
}

func SetValue(fsys files.FS, root string, l Layer, path, text string) error {
	if st, err := fsys.Stat(root); err != nil || !st.IsDir() {
		return &Error{Path: root, Msg: "repository directory not found"}
	}
	v, err := ParseValue(text)
	if err != nil {
		return &Error{Path: l.Rel(), Msg: path + ": " + err.Error()}
	}
	rel := l.Rel()
	file, err := layerFile(root, l)
	if err != nil {
		return err
	}
	b, err := ReadIn(fsys, root, file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return &Error{Path: rel, Msg: err.Error(), Err: err}
	}
	exists := err == nil
	src := string(b)
	if _, err := Parse(rel, b); err != nil {
		return fmt.Errorf("can't edit %s automatically: %w", rel, err)
	}
	out, err := setPath(src, SplitPath(path), v)
	if err != nil {
		return &Error{Path: rel, Msg: err.Error()}
	}
	if out == src || !exists && strings.TrimSpace(out) == "" {
		return nil
	}
	if _, err := Parse(rel, []byte(out)); err != nil {
		return fmt.Errorf("can't edit %s automatically: %w", rel, err)
	}
	got, ok := Lookup([]byte(out), path)[path]
	if text == "" && ok || text != "" && (!ok || !SameValue(got.Text, text)) {
		return &Error{Path: rel, Msg: "can't edit " + path + " automatically; change it in the file"}
	}
	if err := onlySet(l, b, []byte(out), []string{path}); err != nil {
		return err
	}
	if err := EnsureGitignore(fsys, root); err != nil {
		return err
	}
	if err := writeOwn(fsys, root, file, []byte(out), []string{path}); err != nil {
		return &Error{Path: rel, Msg: err.Error(), Err: err}
	}
	return nil
}

func setPath(src string, path []string, v *yaml.Node) (string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(src), &doc); err != nil {
		return "", fmt.Errorf("can't edit a file that doesn't read: %s", strings.TrimPrefix(err.Error(), "yaml: "))
	}
	lines := strings.SplitAfter(src, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	if n := len(lines); n > 0 && !strings.HasSuffix(lines[n-1], "\n") {
		lines[n-1] += "\n"
	}
	root := rootOf(&doc)
	if root == nil && strings.TrimSpace(stripComments(src)) != "" {
		return "", errors.New("the file isn't a list of keys")
	}
	var keys, vals []*yaml.Node
	m := root
	for _, part := range path {
		k, val := find(m, part)
		if k == nil {
			break
		}
		keys, vals = append(keys, k), append(vals, val)
		m = val
	}
	for j := 0; j < len(keys)-1; j++ {
		if vals[j].Kind == yaml.MappingNode && vals[j].Style&yaml.FlowStyle != 0 && len(vals[j].Content) > 0 {
			return "", fmt.Errorf("write %s as one key per line to change it from the app", JoinPath(path[:j+1]...))
		}
	}
	if len(keys) == len(path) {
		i := len(path) - 1
		k := keys[i]
		start, end := k.Line-1, blockEnd(lines, k.Line, k.Column-1)
		if v == nil {
			for j := i - 1; j >= 0; j-- {
				if len(vals[j].Content) != 2 || keys[j].Line >= keys[j+1].Line {
					break
				}
				start = keys[j].Line - 1
			}
			return join(lines[:start], "", lines[end:]), nil
		}
		return join(lines[:start], render(path[i], v, k.Column-1), lines[end:]), nil
	}
	if v == nil {
		return src, nil
	}
	i := len(keys)
	nested := v
	for j := len(path) - 1; j > i; j-- {
		w := mapping()
		put(w, path[j], nested)
		nested = w
	}
	if i == 0 {
		add := render(path[0], nested, 0)
		if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
			add = "\n" + add
		}
		return strings.Join(lines, "") + add, nil
	}
	pk, pv := keys[i-1], vals[i-1]
	if oneWordServer(pv, path[:i]) {
		ind := strings.Repeat(" ", pk.Column-1)
		lines[pk.Line-1] = ind + keyText(path[i-1]) + ":\n" + ind + "  through: " + FlowText(pv) + "\n"
		return setPath(strings.Join(lines, ""), path, v)
	}
	empty := pv.Kind == yaml.MappingNode && len(pv.Content) == 0 || pv.Kind == yaml.ScalarNode && pv.Tag == "!!null"
	if pv.Kind != yaml.MappingNode && !empty {
		return "", fmt.Errorf("can't edit %s automatically; change it in the file", JoinPath(path...))
	}
	if pv.Kind == yaml.MappingNode && pv.Style&yaml.FlowStyle != 0 && !empty {
		return "", fmt.Errorf("write %s as one key per line to change it from the app", JoinPath(path[:i]...))
	}
	indent := pk.Column - 1 + 2
	at := blockEnd(lines, pk.Line, pk.Column-1)
	if empty {
		lines[pk.Line-1] = strings.Repeat(" ", pk.Column-1) + keyText(path[i-1]) + ":\n"
		at = pk.Line
	} else {
		indent = pv.Content[0].Column - 1
	}
	return join(lines[:at], render(path[i], nested, indent), lines[at:]), nil
}

func keyText(key string) string {
	b, err := yaml.Marshal(key)
	if err != nil {
		return key
	}
	return strings.TrimSuffix(string(b), "\n")
}

var KeyPaths = []string{
	"agent.command", "agent.dir", "agent.effort", "run", "run-name", "account", "accounts.*",
	"icon", "colour",
	"sandbox.runs-in", "sandbox.network", "sandbox.except", "sandbox.ports",
	"sandbox.docker", "sandbox.allow-sudo", "sandbox.edits-and-commands", "sandbox.git", "sandbox.worktrees",
	"sandbox.home", "sandbox.skills", "sandbox.tools", "sandbox.other-spaces.*",
	"sandbox.image.dockerfile", "sandbox.image.context", "sandbox.image.tag",
	"sandbox.image.user", "sandbox.image.own-claude", "sandbox.image.args.*",
	"sandbox.agent", "sandbox.env.*", "sandbox.caches.*", "sandbox.built-inside",
	"sandbox.folders.*", "sandbox.secrets.*", "sandbox.setup", "sandbox.services.*",
	"sandbox.limits.memory-mb", "sandbox.limits.cpus",
	"sandbox.limits.memory-percent", "sandbox.limits.cpus-percent",
	"sandbox.vm.cpus", "sandbox.vm.memory-gb", "sandbox.vm.disk-gb", "sandbox.vm.stop-after-min",
	"sandbox.extras",
	"mcp.through", "mcp.hold-writes", "mcp.read-only", "mcp.not-marked", "mcp.destructive",
	"mcp.servers.*.through", "mcp.servers.*.hold-writes", "mcp.servers.*.read-only",
	"mcp.servers.*.not-marked", "mcp.servers.*.destructive", "mcp.servers.*.tools.*",
	"worktree.path", "worktree.on-create", "worktree.on-remove",
	"review.disabled", "review.patterns", "review.rules.*",
	"tools.*", "tool-updates.*", "packages",
	"frozen.*", "frozen-packages", "actions",
}

func MatchPath(pattern, path string) bool {
	if !strings.ContainsRune(pattern, '"') && !strings.ContainsRune(path, '"') {
		for {
			pp, prest, pmore := strings.Cut(pattern, ".")
			kp, krest, kmore := strings.Cut(path, ".")
			if pp != "*" && pp != kp {
				return false
			}
			if !pmore {
				return true
			}
			if !kmore {
				return false
			}
			pattern, path = prest, krest
		}
	}
	p, k := SplitPath(pattern), SplitPath(path)
	if len(k) < len(p) {
		return false
	}
	for i := range p {
		if p[i] != "*" && p[i] != k[i] {
			return false
		}
	}
	return true
}

func SetValueText(rel string, b []byte, path, text string) ([]byte, error) {
	v, err := ParseValue(text)
	if err != nil {
		return nil, &Error{Path: rel, Msg: path + ": " + err.Error()}
	}
	if _, err := Parse(rel, b); err != nil {
		return nil, err
	}
	out, err := setPath(string(b), SplitPath(path), v)
	if err != nil {
		return nil, &Error{Path: rel, Msg: err.Error()}
	}
	if _, err := Parse(rel, []byte(out)); err != nil {
		return nil, err
	}
	return []byte(out), nil
}
