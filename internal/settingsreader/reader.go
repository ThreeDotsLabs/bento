package settingsreader

import (
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

const InSearch = true

const (
	MinScore  = 2.5
	MinMargin = 1.5
)

type World struct {
	Spaces  []string
	Current string
	Now     func(space, key string) string
	RunsIn  func(space string) string
}

func (w World) now(space, key string) string {
	if w.Now == nil {
		return ""
	}
	return w.Now(space, key)
}

func (w World) runsIn(space string) string {
	if w.RunsIn == nil {
		return ""
	}
	return w.RunsIn(space)
}

type Reading struct {
	Key           string
	Space         string
	Value, Old    string
	Direction     spacesettings.Direction
	Score, Margin float64
}

func (r Reading) Same() bool { return strings.TrimSpace(r.Value) == strings.TrimSpace(r.Old) }

type Reader struct{}

func New() *Reader {
	build()
	return &Reader{}
}

func (r *Reader) Read(w World, text string) (Reading, bool) {
	cands := r.Candidates(w, text)
	if len(cands) == 0 {
		return Reading{}, false
	}
	best := cands[0]
	if best.Score < MinScore || best.Margin < MinMargin {
		return Reading{}, false
	}
	if !Quick(best.Space, best.Key) || best.Direction != spacesettings.Neutral {
		return Reading{}, false
	}
	if best.another || best.Same() && !best.stated {
		return Reading{}, false
	}
	if best.Direction == spacesettings.Looser && !best.named {
		return Reading{}, false
	}
	return best.Reading, true
}

type Candidate struct {
	Reading
	named   bool
	stated  bool
	another bool
}

func (c Candidate) Named() bool { return c.named }

func (r *Reader) Candidates(w World, text string) []Candidate {
	build()
	wi := readWish(w, text)
	if wi.refuse {
		return nil
	}
	var out []Candidate
	for i := range targets {
		t := &targets[i]
		if c, ok := wi.try(w, t); ok {
			out = append(out, c)
		}
	}
	if wi.shortcut() {
		for i := range shortcutTargets {
			if c, ok := wi.try(w, &shortcutTargets[i]); ok {
				out = append(out, c)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Candidate) int {
		switch {
		case a.Score > b.Score:
			return -1
		case a.Score < b.Score:
			return 1
		}
		return 0
	})
	for i := range out {
		other := 0.0
		found := false
		for j := range out {
			if j == i || (out[j].Key == out[i].Key && out[j].Space == out[i].Space) {
				continue
			}
			if !found || out[j].Score > other {
				other, found = out[j].Score, true
			}
		}
		out[i].Margin = out[i].Score
		if found {
			out[i].Margin = out[i].Score - other
		}
	}
	return out
}

func (wi *wish) try(w World, t *target) (Candidate, bool) {
	if t.space && wi.space == "" {
		return Candidate{}, false
	}
	need, ok := wi.bestNeed(w, t)
	if !ok {
		return Candidate{}, false
	}
	space := ""
	if t.space {
		space = wi.space
	}
	old := w.now(space, t.key)
	v, ok := wi.value(w, t, need, space, old)
	if !ok {
		return Candidate{}, false
	}
	c := Candidate{Reading: Reading{Key: v.key, Space: space, Value: v.text, Old: old}}
	if c.Key == "" {
		c.Key = t.key
	}
	if v.key != "" && v.key != t.key {
		c.Old = w.now(space, v.key)
	}
	c.Direction = direction(t, c.Key, c.Old, c.Value)
	c.named = (v.src == srcExplicit || v.src == srcBare && wi.unknownWords(t, v) == 0) && wi.anyAlt(w, t.loose, true)
	c.stated = v.src == srcExplicit && !v.own || (v.src == srcBare || v.own) && wi.saysOnly(t, v)
	c.another = wi.namesAnother(t)
	c.Score = wi.score(w, t, need, v)
	return c, true
}

func direction(t *target, key, old, new string) spacesettings.Direction {
	if t.space {
		r, ok := spacesettings.Find(key)
		if !ok {
			return spacesettings.Looser
		}
		return r.Direction(old, new)
	}
	r, ok := appsettings.Find(key)
	if !ok {
		return spacesettings.Looser
	}
	return r.Direction(old, new)
}
