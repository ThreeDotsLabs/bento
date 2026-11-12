package app

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/repocheck"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/catalog"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

func (a *App) catalogueOn() bool { return a.State.Settings.Beta(core.BetaTools) }

func (a *App) catalogueNow() bool {
	a.conc.agentsMu.Lock()
	defer a.conc.agentsMu.Unlock()
	return a.conc.catalogue
}

type catalogueRuntime struct {
	mu     sync.Mutex
	loaded *catalog.Catalog
}

func (a *App) toolsCatalog(ctx context.Context) (catalog.Catalog, error) {
	a.catalogue.mu.Lock()
	if c := a.catalogue.loaded; c != nil {
		a.catalogue.mu.Unlock()
		return *c, nil
	}
	a.catalogue.mu.Unlock()
	c, err := once(&a.sbx.flight, "tools-catalogue", func() (catalog.Catalog, error) {
		if a.Sandbox.Catalog != nil {
			return a.Sandbox.Catalog(ctx)
		}
		return a.readCatalog(ctx)
	})
	if err != nil {
		return catalog.Catalog{}, err
	}
	a.catalogue.mu.Lock()
	a.catalogue.loaded = &c
	a.catalogue.mu.Unlock()
	return c, nil
}

func (a *App) readCatalog(ctx context.Context) (catalog.Catalog, error) {
	src, err := a.toolSource(ctx)
	if err != nil {
		return catalog.Catalog{}, err
	}
	c := catalog.Catalog{Picks: tools.Catalogue}
	if m, ok := src.(tools.Mise); ok {
		b, err := m.Registry(ctx)
		if err != nil {
			return catalog.Catalog{}, err
		}
		if c.Registry, err = catalog.ParseRegistry(b); err != nil {
			return catalog.Catalog{}, err
		}
	}
	cache := catalog.Cache{Files: a.Files, Dir: filepath.Join(a.sandboxCache(), "catalog")}
	fetch := catalog.HTTPS{}
	c.Recipes = catalog.Recipes{Fetch: fetch, Cache: cache, Base: catalog.AquaBase, Commit: catalog.AquaCommit}
	keys, err := catalog.DebianKeys()
	if err != nil {
		return catalog.Catalog{}, err
	}
	ix, err := catalog.Debian{Fetch: fetch, Cache: cache, Keys: keys, Base: catalog.SnapshotBase}.
		Load(ctx, catalog.SnapshotAt(a.now().Add(-24*time.Hour)), []tools.Platform{tools.LinuxArm64, tools.LinuxX64})
	if err != nil {
		return c, nil
	}
	c.Debian = ix
	return c, nil
}

func (a *App) repoLookup(ctx context.Context) repocheck.Lookup {
	if !a.catalogueNow() {
		return nil
	}
	c, err := a.toolsCatalog(ctx)
	if err != nil {
		return nil
	}
	return func(name string) (repocheck.Known, bool) {
		q := name
		if name == "docker compose" {
			q = "docker-compose"
		}
		r, ok := c.Find(ctx, q)
		if !ok {
			return repocheck.Known{}, false
		}
		return knownOf(r), true
	}
}

func knownOf(r catalog.Result) repocheck.Known {
	src := map[catalog.Source]repocheck.KnownSource{catalog.FromPicks: repocheck.FromPicks, catalog.FromRegistry: repocheck.FromRegistry, catalog.FromDebian: repocheck.FromDebian}[r.Source]
	return repocheck.Known{Name: r.Name, Source: src, Backend: r.Backend, Checks: r.Checks, Greyed: r.Greyed, Trap: r.Trap}
}

func (a *App) trackedOf(ctx context.Context, root string) (tracked []string, marked map[string]string) {
	r, err := a.gitRepo(root)
	if err != nil {
		return nil, nil
	}
	tracked, err = r.Tracked(ctx)
	if err != nil {
		return nil, nil
	}
	cands := repocheck.Candidates(tracked)
	if len(cands) == 0 {
		return tracked, nil
	}
	attrs, err := r.Attributes(ctx, []string{"linguist-vendored", "linguist-generated"}, cands...)
	if err != nil {
		return tracked, nil
	}
	marked = map[string]string{}
	for p, as := range attrs {
		for name, v := range as {
			if v == "set" || strings.EqualFold(v, "true") {
				marked[p] = name
			}
		}
	}
	return tracked, marked
}
