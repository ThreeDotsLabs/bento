package phpactor

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/langkit"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

func (Adapter) Setup(fsys files.FS, root, file string) *server.Setup {
	dir, _ := langkit.FirstWith(fsys, langkit.Upward(root, file), "composer.json")
	if dir == "" || !needsPackages(fsys, filepath.Join(dir, "composer.json")) {
		return nil
	}
	if _, err := fsys.Stat(filepath.Join(dir, "vendor", "autoload.php")); err == nil {
		return nil
	}
	return &server.Setup{Dir: dir, Missing: "The packages in composer.json aren't installed here (no vendor folder), so phpactor can't see their classes", Name: "composer install", Command: "composer install"}
}

func needsPackages(fsys files.FS, path string) bool {
	b, err := fsys.ReadFile(path)
	if err != nil {
		return false
	}
	var c struct {
		Require map[string]any `json:"require"`
		Dev     map[string]any `json:"require-dev"`
		Config  struct {
			VendorDir string `json:"vendor-dir"`
		} `json:"config"`
	}
	if json.Unmarshal(b, &c) != nil || c.Config.VendorDir != "" {
		return false
	}
	for _, m := range []map[string]any{c.Require, c.Dev} {
		for name := range m {
			if strings.Contains(name, "/") {
				return true
			}
		}
	}
	return false
}
