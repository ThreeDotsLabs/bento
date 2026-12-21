package changelog

const MaxHighlights = 6

type Gap struct {
	Have   string
	Newest string
	Index  []Release
	NotOut []string

	Highlights      []Line
	MoreHighlights  []Line
	New             []Line
	Changed         []Line
	Fixed           []Line
	BeforeChangelog bool
	Before          string
}

func (g Gap) Group(kind string) []Line {
	switch kind {
	case New:
		return g.New
	case Changed:
		return g.Changed
	case Fixed:
		return g.Fixed
	}
	return nil
}

func Missing(f Feed, have, newest string) Gap {
	g := Gap{Have: have, Newest: newest, Before: f.Before}
	f.Sort()
	known := map[string]bool{}
	for _, r := range f.Releases {
		known[r.Version] = true
		if compare(r.Version, have) <= 0 || compare(r.Version, newest) > 0 {
			continue
		}
		g.Index = append(g.Index, r)
	}
	if newest != "" && !known[newest] && compare(newest, have) > 0 {
		g.NotOut = append(g.NotOut, newest)
	}
	var highlights []Line
	for _, r := range g.Index {
		tag := func(ls []Line) []Line {
			out := make([]Line, len(ls))
			for i, l := range ls {
				l.Version = r.Version
				out[i] = l
			}
			return out
		}
		highlights = append(highlights, tag(r.Highlights)...)
		g.New = append(g.New, tag(r.New)...)
		g.Changed = append(g.Changed, tag(r.Changed)...)
		g.Fixed = append(g.Fixed, tag(r.Fixed)...)
	}
	if len(highlights) > MaxHighlights {
		g.Highlights, g.MoreHighlights = highlights[:MaxHighlights], highlights[MaxHighlights:]
	} else {
		g.Highlights = highlights
	}
	g.BeforeChangelog = f.Before != "" && compare(have, f.Before) <= 0
	return g
}
