package app

import (
	"context"
	"log"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/catalog"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/cnf"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
)

func (a *App) ownToolsForHook() []cnf.Own {
	var out []cnf.Own
	for _, sp := range a.State.Spaces {
		for name, ft := range sp.Sandbox.Frozen {
			if ft.Own != nil {
				out = append(out, cnf.Own{Command: name, Space: sp.Name, Source: ft.Own.Source})
			}
		}
	}
	slices.SortFunc(out, func(x, y cnf.Own) int {
		if x.Command != y.Command {
			if x.Command < y.Command {
				return -1
			}
			return 1
		}
		if x.Space < y.Space {
			return -1
		}
		return 1
	})
	return out
}

func (a *App) installHook(s *sandboxStart, helperDir string) bool {
	if !s.hook {
		return false
	}
	a.catalogue.mu.Lock()
	loaded := a.catalogue.loaded
	a.catalogue.mu.Unlock()
	var index []byte
	if loaded != nil {
		index = hookIndex(*loaded, s.hookOwn)
	}
	if err := cnf.Install(a.Files, helperDir, index); err != nil {
		log.Printf("sandbox: %v", err)
		return false
	}
	if index == nil {
		own := s.hookOwn
		a.background(func() {
			c, err := a.toolsCatalog(context.Background())
			if err != nil {
				return
			}
			if err := cnf.Install(a.Files, helperDir, hookIndex(c, own)); err != nil {
				log.Printf("sandbox: %v", err)
			}
		})
	}
	return true
}

func hookIndex(c catalog.Catalog, own []cnf.Own) []byte {
	return cnf.IndexOf(c.Names(), own, image.Commands())
}

func sandboxEnv(sb core.Sandbox, name string) string {
	for _, e := range sb.Env {
		if e.Name == name && !e.FromMac {
			return e.Value
		}
	}
	return ""
}
