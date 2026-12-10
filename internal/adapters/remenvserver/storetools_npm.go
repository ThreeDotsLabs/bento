package remenvserver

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

	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

const npmRegistry = "registry.npmjs.org"

var npmRangeRe = regexp.MustCompile(`^[0-9A-Za-z.^~<>=|* +-]{1,128}$`)

var npmManifestKeys = []string{"name", "private", "version", "dependencies"}

var (
	npmLockKeys     = []string{"lockfileVersion", "settings", "importers", "packages", "snapshots"}
	npmSettingsKeys = []string{"autoInstallPeers", "excludeLinksFromLockfile"}
)

func checkGraph(g *tools.Graph) error {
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
			if !tools.IsNpm("npm:"+name) || !npmRangeRe.MatchString(want) {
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
		Settings  map[string]any `yaml:"settings"`
		Importers map[string]struct {
			Dependencies map[string]struct {
				Version string `yaml:"version"`
			} `yaml:"dependencies"`
		} `yaml:"importers"`
		Packages map[string]struct {
			Resolution map[string]any `yaml:"resolution"`
		} `yaml:"packages"`
	}
	if err := yaml.Unmarshal([]byte(g.Lock), &lock); err != nil {
		return errors.New("its graph's lock doesn't read")
	}
	for k := range lock.Settings {
		if !slices.Contains(npmSettingsKeys, k) {
			return fmt.Errorf("its graph's lock sets %q, which the install doesn't take", k)
		}
	}
	for _, imp := range lock.Importers {
		for name, d := range imp.Dependencies {
			if strings.Contains(d.Version, ":") {
				return fmt.Errorf("its graph takes %s from %q, not the registry", name, d.Version)
			}
		}
	}
	if len(lock.Packages) == 0 {
		return errors.New("its graph locks no package")
	}
	for name, p := range lock.Packages {
		integrity, _ := p.Resolution["integrity"].(string)
		if len(p.Resolution) != 1 || !npmSha512(integrity) {
			return fmt.Errorf("its graph's %s isn't fetched by its sha512 from the registry", name)
		}
	}
	return nil
}

func npmSha512(integrity string) bool {
	b64, ok := strings.CutPrefix(integrity, "sha512-")
	if !ok {
		return false
	}
	sum, err := base64.StdEncoding.DecodeString(b64)
	return err == nil && len(sum) == 64
}

func npmScriptsAllowed(lock tools.Lock, names, allowed []string) error {
	var refused []string
	for _, n := range names {
		e := lock[n]
		if tools.FromNpm(n, e) && e.Graph != nil && e.Graph.Script != "" && !slices.Contains(allowed, n) {
			refused = append(refused, n)
		}
	}
	if len(refused) > 0 {
		return fmt.Errorf("the install script of %s wasn't allowed on the Mac: nothing of it is installed", strings.Join(refused, ", "))
	}
	return nil
}
