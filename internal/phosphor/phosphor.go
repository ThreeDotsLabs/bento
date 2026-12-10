package phosphor

import (
	"slices"
	"sort"
	"strings"
)

type Icon struct {
	Name       string
	Categories []string
	Tags       []string
	Path       string
}

func (i Icon) Parts() []string { return strings.Split(i.Name, "-") }

func Len() int { return len(icons) }

func All() []Icon { return icons[:] }

func Lookup(name string) (Icon, bool) {
	i := sort.Search(len(icons), func(i int) bool { return icons[i].Name >= name })
	if i < len(icons) && icons[i].Name == name {
		return icons[i], true
	}
	return Icon{}, false
}

var Categories = []string{
	"technology & development", "system", "objects", "office", "communications",
	"media", "design", "editor", "maps & travel", "nature", "weather", "people",
	"health & wellness", "commerce", "finances", "games", "arrows", "brands",
}

func ByCategory(category string) []Icon {
	var out []Icon
	for _, ic := range icons {
		if len(ic.Categories) > 0 && ic.Categories[0] == category {
			out = append(out, ic)
		}
	}
	return slices.Clip(out)
}
