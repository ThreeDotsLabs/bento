package app

import (
	"errors"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func ignoredParam(v string) error {
	v = strings.TrimSpace(v)
	switch v {
	case "", string(core.IgnoredAll), string(core.IgnoredNone):
		return nil
	}
	for _, p := range strings.Split(v, ",") {
		if strings.TrimSpace(p) == "" {
			return errors.New(`ignored: "all", "none" or paths of files git ignores, comma-separated`)
		}
	}
	return nil
}

func chosenIgnoredWords(c core.IgnoredChoice) string {
	switch c.Mode {
	case core.IgnoredAll:
		return "all go, the big ones too"
	case core.IgnoredNone:
		return "none go"
	}
	var says []string
	if len(c.Off) > 0 {
		says = append(says, core.NamesAndMore(c.Off, 2)+map[bool]string{true: " stays", false: " stay"}[len(c.Off) == 1])
	}
	if len(c.On) > 0 {
		says = append(says, core.NamesAndMore(c.On, 2)+map[bool]string{true: " goes too", false: " go too"}[len(c.On) == 1])
	}
	return strings.Join(append(says, "the rest go but those over 200 MB"), "; ")
}

func (a *App) ignoredDetail(v string, space, place core.ID) string {
	sp, _ := a.State.Space(space)
	to := a.State.PlaceIn(place)
	var out string
	switch v = strings.TrimSpace(v); v {
	case "":
		c := a.State.IgnoredChoiceOf(space, place)
		out = " · files git ignores: as last chosen for " + sp.Name + " on " + to.Name + ": " + chosenIgnoredWords(c)
	case string(core.IgnoredAll):
		out = " · files git ignores: all, the big ones too"
	case string(core.IgnoredNone):
		out = " · files git ignores: none, they stay where they are"
	default:
		out = " · files git ignores: only " + strings.Join(ignoredPaths(v), ", ")
	}
	if to.TakesNoKeys() {
		out += " · files with keys or tokens stay where they are: " + to.NoKeysWhy()
	}
	return out
}

func ignoredPaths(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (a *App) ignoredTaken(v string, space, place core.ID, listed []core.MoveIgnored) (taken, stays []string) {
	switch v = strings.TrimSpace(v); v {
	case "":
		taken = a.State.IgnoredChoiceOf(space, place).Taken(listed)
	case string(core.IgnoredAll):
		taken = core.IgnoredChoice{Mode: core.IgnoredAll}.Taken(listed)
	case string(core.IgnoredNone):
	default:
		named := ignoredPaths(v)
		for _, ig := range listed {
			if slices.ContainsFunc(named, func(p string) bool { return strings.TrimSuffix(p, "/") == strings.TrimSuffix(ig.Path, "/") }) {
				taken = append(taken, ig.Path)
			}
		}
	}
	for _, ig := range listed {
		if !slices.Contains(taken, ig.Path) {
			stays = append(stays, ig.Path)
		}
	}
	return taken, stays
}

func (a *App) ignoredPicked(v string, space, place core.ID, listed []core.MoveIgnored) *core.IgnoredMode {
	if len(listed) == 0 {
		return nil
	}
	m := core.IgnoredChoose
	switch v = strings.TrimSpace(v); v {
	case "":
		m = a.State.IgnoredChoiceOf(space, place).Mode
	case string(core.IgnoredAll), string(core.IgnoredNone):
		m = core.IgnoredMode(v)
	}
	return &m
}

func asideAfter(param string, stays, keys []string, from, to string) (bool, string) {
	switch {
	case len(keys) > 0:
		why := core.KeysKeepFolderWhy(from, to, keys)
		return false, "; " + strings.ToLower(why[:1]) + why[1:]
	case len(stays) == 0:
		return param != "false", ""
	case param == "true":
		return true, "; the folder on " + from + " is set aside with " + core.NamesAndMore(stays, 2) + " in it, kept 7 days in bento's trash on " + from
	}
	return false, "; the folder on " + from + " stays where it is with " + core.NamesAndMore(stays, 2) + " in it: remove_there: true sets it aside, kept 7 days in bento's trash on " + from
}

func removeThereParam(v string) string {
	switch v {
	case "true", "false":
		return v
	}
	return ""
}

func (a *App) asideOfRun(it core.ApprovalItem, taken, stays []string, f core.MoveFacts, from string) (bool, string) {
	var keys []string
	if place := core.ID(it.Param("place")); place != "" && a.State.PlaceIn(place).TakesNoKeys() {
		keys = keysTaken(taken, f.Secrets)
	}
	return asideAfter(it.Param("remove_there"), stays, keys, from, a.State.PlaceName(core.ID(it.Param("place"))))
}

func keysTaken(taken, secrets []string) []string {
	var out []string
	for _, s := range secrets {
		for _, p := range taken {
			if s == p || strings.HasSuffix(p, "/") && strings.HasPrefix(s, p) {
				out = append(out, s)
				break
			}
		}
	}
	return out
}

func ignoredNote(stays []string, from string) string {
	if len(stays) == 0 {
		return ""
	}
	if len(stays) == 1 {
		return "; of the files git ignores, " + stays[0] + " stays on " + from
	}
	return "; of the files git ignores, " + joinFew(stays) + " stay on " + from
}
