package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"sync"
)

type diagramCache struct {
	mu      sync.Mutex
	entries map[string]*diagramEntry
	used    int
	clock   int
}

type diagramEntry struct {
	img     image.Image
	err     error
	done    bool
	drawing bool
	bytes   int
	used    int
}

var errNoDiagrams = errors.New("no diagram drawer")

const DiagramBudget = 256 << 20

func (a *App) Diagram(src string, scale float32, dark bool) (image.Image, error, bool) {
	key := fmt.Sprintf("%g\x00%t\x00%s", scale, dark, src)
	c := &a.diagrams
	c.mu.Lock()
	if c.entries == nil {
		c.entries = map[string]*diagramEntry{}
	}
	e, have := c.entries[key]
	if !have {
		e = &diagramEntry{}
		c.entries[key] = e
	}
	c.clock++
	e.used = c.clock
	if e.done {
		img, err := e.img, e.err
		c.mu.Unlock()
		return img, err, true
	}
	start := !e.drawing
	e.drawing = true
	c.mu.Unlock()
	if start {
		draw := a.DrawDiagram
		if draw == nil {
			draw = func(context.Context, string, float32, bool) (image.Image, error) { return nil, errNoDiagrams }
		}
		a.background(func() {
			img, err := draw(context.Background(), src, scale, dark)
			a.post(func() {
				c.mu.Lock()
				defer c.mu.Unlock()
				e.img, e.err, e.done, e.drawing = img, err, true, false
				if img != nil {
					e.bytes = img.Bounds().Dx() * img.Bounds().Dy() * 4
				}
				if c.entries[key] != e {
					return
				}
				c.used += e.bytes
				c.evict(a.diagramBudget(), e)
			})
		})
	}
	return nil, nil, false
}

func (a *App) diagramBudget() int {
	if a.DiagramBudget > 0 {
		return a.DiagramBudget
	}
	return DiagramBudget
}

func (c *diagramCache) evict(budget int, keep *diagramEntry) {
	for c.used > budget {
		var oldKey string
		var old *diagramEntry
		for k, e := range c.entries {
			if e == keep || !e.done {
				continue
			}
			if old == nil || e.used < old.used {
				oldKey, old = k, e
			}
		}
		if old == nil {
			return
		}
		delete(c.entries, oldKey)
		c.used -= old.bytes
	}
}
