package app

import (
	"context"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

const plantedEvery = 2 * time.Second

const PlantedRemoved = "bento removed .git/commondir an agent made"

func (a *App) tickPlanted(now time.Time) {
	if now.Sub(a.sbx.plantedAt) < plantedEvery || a.sbx.plantedBusy {
		return
	}
	a.sbx.plantedAt = now
	a.sweepPlanted(a.plantedSpaces())
}

func (a *App) plantedSpaces() []core.ID {
	var out []core.ID
	for pane := range a.sbx.containers {
		sp, _, _, ok := a.State.Pane(pane)
		if !ok || sp.Sandbox.Git != core.GitCommit || slices.Contains(out, sp.ID) {
			continue
		}
		out = append(out, sp.ID)
	}
	return out
}

func (a *App) plantedEvent(spaceID core.ID, rel string) {
	if !slices.Contains(sandbox.PlantedNames, strings.TrimPrefix(rel, ".git/")) || a.sbx.plantedBusy {
		return
	}
	if slices.Contains(a.plantedSpaces(), spaceID) {
		a.sweepPlanted([]core.ID{spaceID})
	}
}

func (a *App) sweepPlanted(spaces []core.ID) {
	if len(spaces) == 0 {
		return
	}
	paths := map[core.ID]string{}
	for _, id := range spaces {
		if sp, ok := a.State.Space(id); ok {
			paths[id] = expandPath(a.Files, sp.Path)
		}
	}
	a.sbx.plantedBusy = true
	a.background(func() {
		removed := map[core.ID][]string{}
		for id, main := range paths {
			common := mainGitFolder(a.Files, main)
			if common == "" {
				continue
			}
			for _, name := range sandbox.PlantedNames {
				p := filepath.Join(common, name)
				if _, err := a.Files.Lstat(p); err != nil {
					continue
				}
				if err := a.Files.RemoveAll(p); err != nil {
					log.Printf("planted git: couldn't remove %s: %v", p, err)
					continue
				}
				log.Printf("planted git: removed %s an agent made in a sandbox", p)
				removed[id] = append(removed[id], p)
			}
		}
		a.post(func() {
			a.sbx.plantedBusy = false
			for id, ps := range removed {
				a.stopPlanters(id, ps)
			}
		})
	})
}

func (a *App) stopPlanters(spaceID core.ID, removed []string) {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return
	}
	var names []string
	for pane, c := range a.sbx.containers {
		psp, _, p, ok := a.State.Pane(pane)
		if !ok || psp.ID != spaceID {
			continue
		}
		names = append(names, p.Title)
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_ = c.engine.Stop(ctx, c.id, 2*time.Second)
		})
	}
	slices.Sort(names)
	who := "its agents"
	if len(names) > 0 {
		who = strings.Join(names, ", ")
	}
	main, _ := sp.MainCheckout()
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{WorktreeID: main.ID,
		Title: PlantedRemoved,
		Body: "An agent in " + sp.Name + "'s sandbox made " + strings.Join(removed, ", ") +
			", which would point git on this Mac at a configuration of its own. bento removed it and stopped the agents that could write the main checkout's git: " + who + ". Each can resume its conversation.",
	}})
}

func mainGitFolder(fsys files.FS, main string) string {
	dot := filepath.Join(main, ".git")
	st, err := fsys.Lstat(dot)
	switch {
	case err != nil:
		return ""
	case st.IsDir():
		return dot
	case !st.Mode().IsRegular():
		return ""
	}
	b, err := fsys.ReadFile(dot)
	if err != nil {
		return ""
	}
	to, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
	if !ok || to == "" {
		return ""
	}
	if !filepath.IsAbs(to) {
		to = filepath.Join(main, to)
	}
	return filepath.Clean(to)
}
