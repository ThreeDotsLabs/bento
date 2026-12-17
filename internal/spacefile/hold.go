package spacefile

import (
	"cmp"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"
)

var holds struct {
	sync.Mutex
	by map[string]held
}

type held struct {
	keys  map[string]string
	inUse map[string]string
}

func Hold(root string, keys, inUse map[string]string) {
	holds.Lock()
	defer holds.Unlock()
	root = filepath.Clean(root)
	if len(keys) == 0 {
		delete(holds.by, root)
		return
	}
	if holds.by == nil {
		holds.by = map[string]held{}
	}
	holds.by[root] = held{keys: maps.Clone(keys), inUse: maps.Clone(inUse)}
}

func Held(root string) map[string]string {
	holds.Lock()
	defer holds.Unlock()
	return maps.Clone(holds.by[filepath.Clean(root)].keys)
}

func heldAt(root string) held {
	holds.Lock()
	defer holds.Unlock()
	h := holds.by[filepath.Clean(root)]
	return held{keys: maps.Clone(h.keys), inUse: maps.Clone(h.inUse)}
}

func holdDoc(root string, doc *yaml.Node) (closed string) {
	h := heldAt(root)
	if len(h.keys) == 0 {
		return ""
	}
	if closed = setAll(doc, h.keys); closed == "" {
		return ""
	}
	*doc = yaml.Node{}
	if setAll(doc, h.inUse) != "" {
		*doc = yaml.Node{}
	}
	return closed
}

func setAll(doc *yaml.Node, keys map[string]string) string {
	if doc.Kind == 0 {
		*doc = yaml.Node{Kind: yaml.DocumentNode}
	}
	if doc.Kind != yaml.DocumentNode {
		return firstKey(keys)
	}
	if len(doc.Content) == 0 {
		doc.Content = []*yaml.Node{mapping()}
	}
	root := doc.Content[0]
	if root.Kind == yaml.ScalarNode && root.Tag == "!!null" {
		root = mapping()
		doc.Content[0] = root
	}
	ks := sortedKeys(keys)
	for _, k := range ks {
		if !RoundTrips(k) {
			return k
		}
		v, err := ParseValue(keys[k])
		if err == nil {
			err = setNode(root, SplitPath(k), nil, v)
		}
		if err != nil {
			return k
		}
	}
	got := Doc{root: rootOf(doc)}
	for _, k := range ks {
		at, ok := got.Lookup(k)[k]
		want := keys[k]
		if ok != (want != "") || ok && !SameValue(at.Text, want) {
			return k
		}
	}
	return ""
}

func firstKey(keys map[string]string) string {
	if ks := sortedKeys(keys); len(ks) > 0 {
		return ks[0]
	}
	return ""
}

func setNode(m *yaml.Node, path, at []string, v *yaml.Node) error {
	if m.Kind != yaml.MappingNode {
		return errors.New(JoinPath(at...) + " isn't a list of keys")
	}
	i := -1
	for j := 0; j+1 < len(m.Content); j += 2 {
		if m.Content[j].Value == path[0] {
			if i >= 0 {
				return errors.New(JoinPath(append(slices.Clone(at), path[0])...) + " is there twice")
			}
			i = j
		}
	}
	if len(path) == 1 {
		switch {
		case v == nil && i >= 0:
			m.Content = slices.Delete(m.Content, i, i+2)
		case v == nil:
		case i >= 0:
			m.Content[i+1] = v
		default:
			m.Content = append(m.Content, str(path[0]), v)
		}
		return nil
	}
	here := append(slices.Clone(at), path[0])
	if i < 0 {
		if v == nil {
			return nil
		}
		m.Content = append(m.Content, str(path[0]), mapping())
		i = len(m.Content) - 2
	}
	child := m.Content[i+1]
	switch {
	case oneWordServer(child, here):
		w := mapping()
		put(w, "through", child)
		m.Content[i+1] = w
	case child.Kind == yaml.ScalarNode && child.Tag == "!!null":
		if v == nil {
			return nil
		}
		m.Content[i+1] = mapping()
	}
	if err := setNode(m.Content[i+1], path[1:], here, v); err != nil {
		return err
	}
	if v == nil && m.Content[i+1].Kind == yaml.MappingNode && len(m.Content[i+1].Content) == 0 {
		m.Content = slices.Delete(m.Content, i, i+2)
	}
	return nil
}

func InUseText(root string, team []byte) (out []byte, closed string) {
	if team == nil || len(Held(root)) == 0 {
		return team, ""
	}
	var doc yaml.Node
	if yaml.Unmarshal(team, &doc) != nil {
		return team, ""
	}
	closed = holdDoc(root, &doc)
	if doc.Kind == 0 || len(doc.Content) == 0 || len(doc.Content[0].Content) == 0 {
		return []byte{}, closed
	}
	b, err := yaml.Marshal(&doc)
	if err != nil {
		return []byte{}, cmp.Or(closed, SharedName)
	}
	return b, closed
}

func sortedKeys(m map[string]string) []string { return slices.Sorted(maps.Keys(m)) }

var own struct {
	sync.Mutex
	by map[string]map[string]string
}

func noteOwn(path string, before, after []byte, set []string) {
	if filepath.Base(path) == LocalName && filepath.Base(filepath.Dir(path)) == Dir {
		noteOwnLocal(filepath.Dir(filepath.Dir(path)))
		return
	}
	if filepath.Base(path) != SharedName || filepath.Base(filepath.Dir(path)) != Dir {
		return
	}
	root := filepath.Clean(filepath.Dir(filepath.Dir(path)))
	was, now := keyValues(before), keyValues(after)
	own.Lock()
	defer own.Unlock()
	if own.by == nil {
		own.by = map[string]map[string]string{}
	}
	m := own.by[root]
	if m == nil {
		m = map[string]string{}
		own.by[root] = m
	}
	wrote := map[string]string{}
	for k, v := range now {
		if !SameValue(was[k], v) && setsKey(set, k) {
			wrote[k] = v
		}
	}
	for k := range was {
		if _, ok := now[k]; !ok && setsKey(set, k) {
			wrote[k] = ""
		}
	}
	maps.Copy(m, wrote)
	release(root, wrote)
}

func setsKey(set []string, key string) bool {
	return set == nil || slices.ContainsFunc(set, func(p string) bool { return MatchPath(p, key) })
}

func onlySet(l Layer, before, after []byte, set []string) error {
	if l != Project {
		return nil
	}
	was, now := keyValues(before), keyValues(after)
	for _, k := range sortedKeys(now) {
		if !setsKey(set, k) && !SameValue(was[k], now[k]) {
			return &Error{Path: l.Rel(), Msg: "can't edit " + strings.Join(set, ", ") + " automatically; change it in the file"}
		}
	}
	for _, k := range sortedKeys(was) {
		if _, ok := now[k]; !ok && !setsKey(set, k) {
			return &Error{Path: l.Rel(), Msg: "can't edit " + strings.Join(set, ", ") + " automatically; change it in the file"}
		}
	}
	return nil
}

func release(root string, wrote map[string]string) {
	holds.Lock()
	defer holds.Unlock()
	h, ok := holds.by[root]
	if !ok {
		return
	}
	keys, inUse := maps.Clone(h.keys), maps.Clone(h.inUse)
	if inUse == nil {
		inUse = map[string]string{}
	}
	for k, v := range wrote {
		delete(keys, k)
		if v == "" {
			delete(inUse, k)
		} else {
			inUse[k] = v
		}
	}
	if len(keys) == 0 {
		delete(holds.by, root)
		return
	}
	holds.by[root] = held{keys: keys, inUse: inUse}
}

func keyValues(b []byte) map[string]string {
	out := map[string]string{}
	doc := ParseDoc(b)
	for _, p := range KeyPaths {
		for k, at := range doc.Lookup(p) {
			if at.Text == "" {
				at.Text = "null"
			}
			out[k] = at.Text
		}
	}
	return out
}

func OwnWrites(root string) map[string]string {
	own.Lock()
	defer own.Unlock()
	return maps.Clone(own.by[filepath.Clean(root)])
}

func ForgetOwn(root, key string) {
	own.Lock()
	defer own.Unlock()
	delete(own.by[filepath.Clean(root)], key)
}
