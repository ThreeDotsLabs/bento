package main

import (
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type mountOf struct {
	from     string
	readOnly bool
}

func updateHeldAt(bundle string, mount func(string) (mountOf, error), writable func(dir string) bool) core.UpdateHeld {
	app := bundle
	copied := strings.Contains(bundle, "/AppTranslocation/")
	if copied {
		m, err := mount(bundle)
		if err != nil || !filepath.IsAbs(m.from) || filepath.Ext(m.from) != ".app" {
			return core.UpdateHeld{Why: core.UpdateHeldUnknown}
		}
		app = m.from
	}
	if strings.HasPrefix(app, "/Volumes/") {
		if m, err := mount(app); err == nil && m.readOnly {
			return core.UpdateHeld{Why: core.UpdateHeldDiskImage, App: app}
		}
	}
	switch {
	case copied:
		return core.UpdateHeld{Why: core.UpdateHeldFolder, App: app}
	case !writable(filepath.Dir(app)):
		return core.UpdateHeld{Why: core.UpdateHeldNoAccess, App: app}
	}
	return core.UpdateHeld{}
}

func updateHeld(exe string) core.UpdateHeld {
	bundle := appBundle(exe)
	if bundle == "" || appVersion == "" || sourceCheckout() != "" {
		return core.UpdateHeld{}
	}
	return updateHeldAt(bundle, mountAt, dirWritable)
}
