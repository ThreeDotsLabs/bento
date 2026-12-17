package tools

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

var npmRangeRe = regexp.MustCompile(`^[0-9A-Za-z.^~<>=|* +-]{1,128}$`)

var npmManifestKeys = []string{"name", "private", "version", "dependencies"}

var (
	npmLockKeys     = []string{"lockfileVersion", "settings", "importers", "packages", "snapshots"}
	npmSettingsKeys = []string{"autoInstallPeers", "excludeLinksFromLockfile"}
)

func CheckGraph(g *Graph) error {
	if g == nil {
		return errors.New("no dependency graph: nothing of it is fetched")
	}
	sum := sha256.Sum256([]byte(g.Lock))
	if g.Digest != "sha256:"+hex.EncodeToString(sum[:]) {
		return errors.New("its graph's digest isn't its lock's sha256: nothing of it is fetched")
	}
	var manifest map[string]json.RawMessage
	if err := json.Unmarshal([]byte(g.Manifest), &manifest); err != nil {
		return errors.New("its graph's package.json doesn't read")
	}
	for k := range manifest {
		if !slices.Contains(npmManifestKeys, k) {
			return fmt.Errorf("its graph's package.json has %q, which mise doesn't write", k)
		}
	}
	if raw, ok := manifest["dependencies"]; ok {
		var deps map[string]string
		if err := json.Unmarshal(raw, &deps); err != nil {
			return errors.New("its graph's dependencies don't read")
		}
		for name, want := range deps {
			if !IsNpm("npm:"+name) || !npmRangeRe.MatchString(want) {
				return fmt.Errorf("its graph names %s %q, which isn't a version of the registry", name, want)
			}
		}
	}
	var top map[string]yaml.Node
	if err := yaml.Unmarshal([]byte(g.Lock), &top); err != nil {
		return errors.New("its graph's lock doesn't read")
	}
	for k := range top {
		if !slices.Contains(npmLockKeys, k) {
			return fmt.Errorf("its graph's lock has %q, which the install doesn't take", k)
		}
	}
	var lock struct {
		Settings  map[string]any                  `yaml:"settings"`
		Importers map[string]map[string]yaml.Node `yaml:"importers"`
		Packages  map[string]map[string]yaml.Node `yaml:"packages"`
		Snapshots map[string]map[string]yaml.Node `yaml:"snapshots"`
	}
	if err := yaml.Unmarshal([]byte(g.Lock), &lock); err != nil {
		return errors.New("its graph's lock doesn't read")
	}
	for k := range lock.Settings {
		if !slices.Contains(npmSettingsKeys, k) {
			return fmt.Errorf("its graph's lock sets %q, which the install doesn't take", k)
		}
	}
	if len(lock.Packages) == 0 {
		return errors.New("its graph locks no package")
	}
	for name, p := range lock.Packages {
		if _, _, ok := lockRef(name); !ok || strings.Contains(name, "(") {
			return fmt.Errorf("its graph's %s isn't a package of the registry at a version", name)
		}
		var resolution map[string]any
		if n, ok := p["resolution"]; !ok || n.Decode(&resolution) != nil {
			return fmt.Errorf("its graph's %s isn't fetched by its sha512 from the registry", name)
		}
		integrity, _ := resolution["integrity"].(string)
		if len(resolution) != 1 || !npmSha512(integrity) {
			return fmt.Errorf("its graph's %s isn't fetched by its sha512 from the registry", name)
		}
		for field, n := range p {
			if !slices.Contains(npmPackageKeys, field) {
				return fmt.Errorf("its graph's %s has %q, which the install doesn't take", name, field)
			}
			if field == "aliasOf" {
				var of string
				if n.Decode(&of) != nil || !IsNpm("npm:"+of) {
					return fmt.Errorf("its graph's %s is another name of %q, no package of the registry", name, n.Value)
				}
			}
		}
	}
	pkg := func(ref string) bool {
		base, peers, ok := lockRef(ref)
		if !ok {
			return false
		}
		for _, p := range append([]string{base}, peers...) {
			if _, ok := lock.Packages[p]; !ok {
				return false
			}
		}
		return true
	}
	dep := func(name, v string) bool {
		base, _, _ := strings.Cut(v, "(")
		if strings.LastIndex(base, "@") > 0 {
			return pkg(v)
		}
		return pkg(name + "@" + v)
	}
	depKinds := []string{"dependencies", "optionalDependencies", "devDependencies"}
	for key, imp := range lock.Importers {
		if key != "." {
			return fmt.Errorf("its graph's lock installs into %q, not its own folder", key)
		}
		for field, node := range imp {
			if !slices.Contains(depKinds, field) {
				return fmt.Errorf("its graph's importer has %q, which the install doesn't take", field)
			}
			var deps map[string]struct {
				Specifier string `yaml:"specifier"`
				Version   string `yaml:"version"`
			}
			if node.Decode(&deps) != nil {
				return fmt.Errorf("its graph's importer has %s that don't read", field)
			}
			for name, d := range deps {
				if !dep(name, d.Version) {
					return fmt.Errorf("its graph takes %s from %q, no package of its lock", name, d.Version)
				}
			}
		}
	}
	for key, snap := range lock.Snapshots {
		if !pkg(key) {
			return fmt.Errorf("its graph's snapshot %s is no package of its lock", key)
		}
		for field, node := range snap {
			switch {
			case field == "optional", field == "transitivePeerDependencies":
			case field == "dependencies", field == "optionalDependencies":
				var deps map[string]string
				if node.Decode(&deps) != nil {
					return fmt.Errorf("its graph's snapshot %s has %s that don't read", key, field)
				}
				for name, v := range deps {
					if !dep(name, v) {
						return fmt.Errorf("its graph's snapshot %s takes %s from %q, no package of its lock", key, name, v)
					}
				}
			default:
				return fmt.Errorf("its graph's snapshot %s has %q, which the install doesn't take", key, field)
			}
		}
	}
	return nil
}

var npmPackageKeys = []string{"resolution", "engines", "cpu", "os", "libc", "hasBin", "deprecated", "peerDependencies", "peerDependenciesMeta", "aliasOf"}

var npmVersionRe = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)

func lockRef(ref string) (base string, peers []string, ok bool) {
	base, suffix, _ := strings.Cut(ref, "(")
	if suffix != "" {
		suffix = "(" + suffix
		if !strings.HasSuffix(suffix, ")") {
			return "", nil, false
		}
		peers = strings.FieldsFunc(suffix, func(r rune) bool { return r == '(' || r == ')' })
	}
	for _, p := range append([]string{base}, peers...) {
		at := strings.LastIndex(p, "@")
		if at <= 0 || !IsNpm("npm:"+p[:at]) || !npmVersionRe.MatchString(p[at+1:]) {
			return "", nil, false
		}
	}
	return base, peers, true
}

func npmSha512(integrity string) bool {
	b64, ok := strings.CutPrefix(integrity, "sha512-")
	if !ok {
		return false
	}
	sum, err := base64.StdEncoding.DecodeString(b64)
	return err == nil && len(sum) == 64
}
