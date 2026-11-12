package spacefile

import (
	"maps"
	"path/filepath"
	"slices"
	"sync"
)

var holds struct {
	sync.Mutex
	by map[string]map[string]string
}

func Hold(root string, keys map[string]string) {
	holds.Lock()
	defer holds.Unlock()
	root = filepath.Clean(root)
	if len(keys) == 0 {
		delete(holds.by, root)
		return
	}
	if holds.by == nil {
		holds.by = map[string]map[string]string{}
	}
	holds.by[root] = maps.Clone(keys)
}

func Held(root string) map[string]string {
	holds.Lock()
	defer holds.Unlock()
	return maps.Clone(holds.by[filepath.Clean(root)])
}

func held(root string, team []byte) []byte {
	keys := Held(root)
	if len(keys) == 0 {
		return team
	}
	out, _ := HoldText(team, keys)
	return out
}

func HoldText(team []byte, keys map[string]string) ([]byte, error) {
	src := string(team)
	var first error
	for _, k := range sortedKeys(keys) {
		v, err := ParseValue(keys[k])
		if err == nil {
			var out string
			if out, err = setPath(src, SplitPath(k), v); err == nil {
				src = out
				continue
			}
		}
		if first == nil {
			first = &Error{Path: Project.Rel(), Msg: k + ": " + err.Error()}
		}
	}
	return []byte(src), first
}

func sortedKeys(m map[string]string) []string { return slices.Sorted(maps.Keys(m)) }

var own struct {
	sync.Mutex
	by map[string]map[string]string
}

func noteOwn(path string, before, after []byte) {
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
	for k, v := range now {
		if !SameValue(was[k], v) {
			m[k] = v
		}
	}
	for k := range was {
		if _, ok := now[k]; !ok {
			m[k] = ""
		}
	}
}

func keyValues(b []byte) map[string]string {
	out := map[string]string{}
	for _, p := range KeyPaths {
		for k, at := range Lookup(b, p) {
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
