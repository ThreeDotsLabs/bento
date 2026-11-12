package catalog

import (
	"encoding/json"
	"fmt"
	"strings"
)

type RegistryTool struct {
	Name        string   `json:"short"`
	Backends    []string `json:"backends"`
	Bins        []string `json:"bins"`
	Description string   `json:"description"`
	Aliases     []string `json:"aliases"`
}

var pluginBackends = []string{"asdf", "vfox"}

const PluginsOnly = "only through plugin scripts (vfox, asdf), which bento doesn't run"

func (t RegistryTool) Usable() []string {
	var out []string
	for _, b := range t.Backends {
		kind, _, _ := strings.Cut(b, ":")
		plugin := false
		for _, p := range pluginBackends {
			plugin = plugin || kind == p
		}
		if !plugin {
			out = append(out, b)
		}
	}
	return out
}

func (t RegistryTool) Backend() string {
	if u := t.Usable(); len(u) > 0 {
		return u[0]
	}
	return ""
}

func ParseRegistry(b []byte) ([]RegistryTool, error) {
	var ts []RegistryTool
	if err := json.Unmarshal(b, &ts); err != nil {
		return nil, fmt.Errorf("reading mise's registry: %w", err)
	}
	for _, t := range ts {
		if t.Name == "" || len(t.Backends) == 0 {
			return nil, fmt.Errorf("reading mise's registry: an entry without a name or a backend (%q)", t.Name)
		}
	}
	return ts, nil
}
