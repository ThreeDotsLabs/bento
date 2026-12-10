package sandbox

import (
	"maps"
	"reflect"
	"slices"
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type ChangeItem struct {
	Name, Words string
}

var startItems = map[string]func(had, now core.Sandbox) []ChangeItem{
	"Addresses let through": func(had, now core.Sandbox) []ChangeItem {
		return itemsOf(had.Except, now.Except, func(e core.NetException) string { return e.Address },
			func(e core.NetException) string { return e.Address + " let through" })
	},
	"Ports": func(had, now core.Sandbox) []ChangeItem {
		name := func(p core.SandboxPort) string { return "port " + strconv.Itoa(p.Port) }
		return itemsOf(had.Ports, now.Ports, name, func(p core.SandboxPort) string {
			if p.Keep {
				return name(p) + " opened, at the same number"
			}
			return name(p) + " opened"
		})
	},
	"Secrets": func(had, now core.Sandbox) []ChangeItem {
		return itemsOf(had.Secrets, now.Secrets, func(s core.Secret) string { return s.Name },
			func(s core.Secret) string { return "secret " + s.Name })
	},
	"Extra folders": func(had, now core.Sandbox) []ChangeItem {
		return itemsOf(had.Mounts, now.Mounts, func(m core.SandboxMount) string { return m.Source }, folderWords)
	},
	"Caches": func(had, now core.Sandbox) []ChangeItem {
		return itemsOf(had.Caches, now.Caches, func(c core.CacheChoice) string { return c.Name + " cache" },
			func(c core.CacheChoice) string { return c.Name + " cache, " + cacheWords(now.Type, c.Strategy) })
	},
	"GPU and extras": func(had, now core.Sandbox) []ChangeItem {
		return itemsOf(had.Extras, now.Extras, extraWords, extraWords)
	},
	"Folders built inside": func(had, now core.Sandbox) []ChangeItem {
		return itemsOf(had.Folders, now.Folders, func(f string) string { return f },
			func(f string) string { return f + ", built inside" })
	},
	"Variables": func(had, now core.Sandbox) []ChangeItem {
		return itemsOf(had.Env, now.Env, func(e core.EnvVar) string { return e.Name }, func(e core.EnvVar) string {
			if e.FromMac {
				return e.Name + " from your Mac"
			}
			return e.Name + "=" + clipped(e.Value, 30)
		})
	},
	"Tools": func(had, now core.Sandbox) []ChangeItem {
		type tool struct{ name, version string }
		list := func(m map[string]string) []tool {
			var out []tool
			for _, n := range slices.Sorted(maps.Keys(m)) {
				out = append(out, tool{n, m[n]})
			}
			return out
		}
		return itemsOf(list(had.Toolchains), list(now.Toolchains), func(t tool) string { return t.name },
			func(t tool) string { return t.name + " " + t.version })
	},
	"Packages": func(had, now core.Sandbox) []ChangeItem {
		return itemsOf(had.Packages, now.Packages, func(p string) string { return p }, func(p string) string { return p })
	},
	"Your other spaces' files": func(had, now core.Sandbox) []ChangeItem {
		read := func(o core.OtherSpaces) []string {
			var out []string
			if o.Every.Read {
				out = append(out, "every other space")
			}
			for _, f := range o.Folders() {
				if o.Spaces[f].Read {
					out = append(out, f)
				}
			}
			return out
		}
		return itemsOf(read(had.OtherSpaces), read(now.OtherSpaces), func(f string) string { return f + "'s files" },
			func(f string) string { return f + "'s files, read-only" })
	},
}

func itemsOf[T any](had, now []T, name, words func(T) string) []ChangeItem {
	var out []ChangeItem
	for _, x := range now {
		i := slices.IndexFunc(had, func(y T) bool { return name(y) == name(x) })
		if i >= 0 && reflect.DeepEqual(had[i], x) {
			continue
		}
		out = append(out, ChangeItem{Name: name(x), Words: words(x)})
	}
	for _, x := range had {
		if !slices.ContainsFunc(now, func(y T) bool { return name(y) == name(x) }) {
			out = append(out, ChangeItem{Name: name(x), Words: name(x) + ", taken out"})
		}
	}
	return out
}

func folderWords(m core.SandboxMount) string {
	w := m.Source
	if m.Target != "" && m.Target != m.Source {
		w += " at " + m.Target
	}
	if m.ReadOnly {
		return w + ", read-only"
	}
	return w + ", writable"
}

func cacheWords(t core.SandboxType, s core.CacheStrategy) string {
	if t == core.SandboxVM && s == core.CacheShared {
		return "shared by this space's agents, in its own Private VM"
	}
	switch s {
	case core.CacheGoMac:
		return "per space, with your Mac's Go downloads"
	case core.CacheMacRead:
		return "per space, with your Mac's downloads read-only"
	case core.CacheCopy:
		return "per space, copied from your Mac"
	case core.CacheShared:
		return "shared by every space"
	case core.CacheMac:
		return "your Mac's own folder"
	}
	return "per space"
}

func extraWords(x string) string {
	switch x {
	case core.ExtraGPU:
		return "the GPU"
	case core.ExtraWebKit:
		return "WebKit"
	case core.ExtraTerminals:
		return "new terminals"
	}
	return x
}

func clipped(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
